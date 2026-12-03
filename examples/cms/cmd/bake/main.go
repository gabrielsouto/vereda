// Comando bake do CMS, como o bin/cake bake do CakePHP:
//
//	go run ./cmd/bake all tags            # lê o esquema do SQLite da demonstração
//	go run ./cmd/bake all tags --update   # regrava só o que não foi editado
//	go run ./cmd/bake all tags --force    # sobrescreve arquivos existentes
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

func introspect(ctx context.Context, invocation *console.Invocation, table string) (bake.Table, error) {
	var db *sql.DB
	var err error
	dialect := "sqlite"
	if dsn := os.Getenv("CMS_SQLSERVER_DSN"); dsn != "" {
		db, err = sql.Open("sqlserver", dsn)
		dialect = "sqlserver"
	} else if dsn := os.Getenv("CMS_MYSQL_DSN"); dsn != "" {
		db, err = sql.Open("mysql", dsn)
		dialect = "mysql"
	} else if path := invocation.Option("sqlite"); path != "" {
		db, err = sql.Open("sqlite", path)
	} else {
		db, err = data.Demo(ctx)
	}
	if err != nil {
		return bake.Table{}, err
	}
	defer db.Close()
	return bake.Introspect(ctx, db, dialect, table)
}
