package main

import (
	"context"
	"database/sql"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gabrielsouto/vereda/examples/cms/data"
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
	handler, err := buildRoutes(db.Queries, db.Dialect, os.Getenv("VEREDA_HTTP_DIAGNOSTICS") == "1", slog.Default())
	if err != nil {
		return err
	}
	server := http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("CMS em http://%s/articles", server.Addr)
	return server.ListenAndServe()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
