package main

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"example.org/vereda/orm"
	_ "github.com/microsoft/go-mssqldb"
	_ "modernc.org/sqlite"
)

//go:embed data/schema.sql
var schema string

//go:embed data/seed.sql
var seed string

// Migrações do SQLite, aplicadas em ordem de nome depois do esquema e dos dados.
//
//go:embed data/sqlite/*.sql
var sqliteMigrations embed.FS

func demoDB(ctx context.Context) (*sql.DB, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	// Em SQLite, cada conexão com :memory: teria um banco próprio.
	db.SetMaxOpenConns(1)
	statements := []string{"PRAGMA foreign_keys = ON", schema, seed}
	names, err := fs.Glob(sqliteMigrations, "data/sqlite/*.sql")
	if err != nil {
		db.Close()
		return nil, err
	}
	for _, name := range names { // fs.Glob devolve os nomes em ordem
		content, err := sqliteMigrations.ReadFile(name)
		if err != nil {
			db.Close()
			return nil, err
		}
		statements = append(statements, string(content))
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var db *sql.DB
	var err error
	// O dialeto acompanha o driver, como o 'driver' da configuração Datasources do Cake.
	dialect := orm.SQLite
	if dsn := os.Getenv("CMS_SQLSERVER_DSN"); dsn != "" {
		db, err = sql.Open("sqlserver", dsn)
		dialect = orm.SQLServer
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
	addr := os.Getenv("CMS_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	server := http.Server{Addr: addr, Handler: routes(db, dialect), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("CMS em http://%s/articles", server.Addr)
	return server.ListenAndServe()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
