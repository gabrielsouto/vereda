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
	"github.com/gabrielsouto/vereda/orm"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
)

// demoDB é o banco SQLite em memória do modo de demonstração e dos testes.
func demoDB(ctx context.Context) (*sql.DB, error) { return data.Demo(ctx) }

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var db *sql.DB
	var err error
	// O dialeto acompanha o driver, como o 'driver' da configuração Datasources do Cake.
	dialect, mysql := orm.SQLite, false
	if dsn := os.Getenv("CMS_SQLSERVER_DSN"); dsn != "" {
		db, err = sql.Open("sqlserver", dsn)
		dialect = orm.SQLServer
	} else if dsn := os.Getenv("CMS_MYSQL_DSN"); dsn != "" {
		db, err = sql.Open("mysql", dsn)
		dialect, mysql = orm.MySQL, true
	} else {
		db, err = demoDB(ctx)
	}
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return err
	}
	// A chave assina os cookies auxiliares. As sessões de login ficam em memória.
	if key := os.Getenv("SESSION_KEY"); key != "" {
		sessionKey = []byte(key)
	}
	addr := os.Getenv("CMS_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	// O driver do MySQL só aceita parâmetros posicionais (?).
	var conn orm.Queryer = db
	if mysql {
		conn = orm.Positional(db)
	}
	handler, err := buildRoutes(conn, dialect, os.Getenv("VEREDA_HTTP_DIAGNOSTICS") == "1", slog.Default())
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
