// Comando bake do CMS, como o bin/cake bake do CakePHP:
//
//	go run ./cmd/bake all tags            # lê o esquema do SQLite da demonstração
//	go run ./cmd/bake all tags --update   # regrava só o que não foi editado
//	go run ./cmd/bake all tags --force    # sobrescreve arquivos existentes
//	go run ./cmd/bake model tags          # só a entidade e a Table
//	go run ./cmd/bake fixture tags --count 3
//	go run ./cmd/bake model               # lista as tabelas
//	go run ./cmd/bake all all             # todas as tabelas (ou --everything)
//	go run ./cmd/bake command "report daily" --dir caminho
//
// Com CMS_SQLSERVER_DSN ou CMS_MYSQL_DSN definido, o esquema vem do SQL Server ou do MySQL.
// O gerador e os comandos ficam no framework (github.com/gabrielsouto/vereda/bake); este
// executável só acrescenta a conexão com os drivers da aplicação.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/signal"

	"github.com/gabrielsouto/vereda/bake"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	program := console.New("bake")
	if err := bake.Register(program, bake.CLI{
		Introspect: introspect,
		Tables:     tables,
		AllOptions: []console.Option{{Name: "sqlite", Help: "Arquivo SQLite para introspecção"}},
		Ungrouped:  true,
	}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(console.ExitError)
	}
	code := program.Execute(ctx, os.Args[1:], console.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
	stop()
	os.Exit(code)
}

// open escolhe o banco como antes: SQL Server, MySQL, --sqlite ou a demonstração.
func open(ctx context.Context, invocation *console.Invocation) (*sql.DB, string, error) {
	if dsn := os.Getenv("CMS_SQLSERVER_DSN"); dsn != "" {
		db, err := sql.Open("sqlserver", dsn)
		return db, "sqlserver", err
	}
	if dsn := os.Getenv("CMS_MYSQL_DSN"); dsn != "" {
		db, err := sql.Open("mysql", dsn)
		return db, "mysql", err
	}
	if path := invocation.Option("sqlite"); path != "" {
		db, err := sql.Open("sqlite", path)
		return db, "sqlite", err
	}
	db, err := data.Demo(ctx)
	return db, "sqlite", err
}

func introspect(ctx context.Context, invocation *console.Invocation, table string) (bake.Table, error) {
	db, dialect, err := open(ctx, invocation)
	if err != nil {
		return bake.Table{}, err
	}
	defer db.Close()
	return bake.Introspect(ctx, db, dialect, table)
}

func tables(ctx context.Context, invocation *console.Invocation) ([]string, error) {
	db, dialect, err := open(ctx, invocation)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return bake.Tables(ctx, db, dialect)
}
