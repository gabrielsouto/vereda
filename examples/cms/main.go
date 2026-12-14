package main

import (
	"context"
	"database/sql"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	"github.com/gabrielsouto/vereda/logging"
	"github.com/gabrielsouto/vereda/orm"
)

// demoDB é o banco SQLite em memória do modo de demonstração e dos testes.
func demoDB(ctx context.Context) (*sql.DB, error) { return data.Demo(ctx) }

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := data.Open(ctx)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	// A chave assina os cookies auxiliares. As sessões de login ficam em memória.
	if key := os.Getenv("SESSION_KEY"); key != "" {
		sessionKey = []byte(key)
	}
	addr := os.Getenv("CMS_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	logger, closeLogs, err := cmsLogger(os.Getenv("CMS_LOG_DIR"))
	if err != nil {
		return err
	}
	defer closeLogs()
	queries := db.Queries
	if logger != slog.Default() {
		queries = orm.LogQueries(queries, logger)
	}
	handler, err := buildRoutes(queries, db.Dialect, os.Getenv("VEREDA_HTTP_DIAGNOSTICS") == "1", logger)
	if err != nil {
		return err
	}
	if logger != slog.Default() {
		handler = logging.Requests(logger)(handler)
	}
	server := http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("CMS em http://%s/articles", server.Addr)
	return server.ListenAndServe()
}

// cmsLogger monta os destinos de log. Com CMS_LOG_DIR, cada destino é um
// arquivo, como os FileLog do app_local.php da referência: debug e error
// recebem só registros sem canal; queries, request e audit, só o próprio
// canal. Sem a variável, vale o slog.Default, sem SQL nem linha de requisição.
func cmsLogger(dir string) (*slog.Logger, func(), error) {
	if dir == "" {
		return slog.Default(), func() {}, nil
	}
	type spec struct {
		name    string
		levels  []slog.Level
		channel string
	}
	specs := []spec{
		{"debug", []slog.Level{slog.LevelDebug, slog.LevelInfo}, ""},
		{"error", []slog.Level{slog.LevelWarn, slog.LevelError}, ""},
		{"queries", nil, orm.QueriesChannel},
		{"request", nil, logging.RequestChannel},
		{"audit", nil, "audit"},
	}
	var destinations []logging.Destination
	var closers []func() error
	closeAll := func() {
		for _, c := range closers {
			c()
		}
	}
	for _, s := range specs {
		handler, closer, err := logging.File(dir, s.name+".log", slog.LevelDebug)
		if err != nil {
			closeAll()
			return nil, nil, err
		}
		closers = append(closers, closer.Close)
		d := logging.Destination{Name: s.name, Handler: handler, Levels: s.levels}
		if s.channel != "" {
			d.Channels = []string{s.channel}
		}
		destinations = append(destinations, d)
	}
	return logging.New(destinations...), closeAll, nil
}

func main() {
	if len(os.Args) > 1 {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		program, err := maintenance()
		if err != nil {
			log.Fatal(err)
		}
		os.Exit(program.ExecuteCLI(ctx, os.Args[1:], console.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}))
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
