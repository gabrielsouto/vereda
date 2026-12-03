// Comando de migrations do CMS, como o bin/cake migrations do CakePHP:
//
//	go run ./cmd/migrate status --sqlite notas.sqlite
//	go run ./cmd/migrate up                    # aplica as versões pendentes
//	go run ./cmd/migrate down                  # reverte a última versão
//	go run ./cmd/migrate inspect volumes       # esquema lido do banco, em JSON
//	go run ./cmd/migrate resolve 4 --applied   # encerra uma versão interrompida (MySQL)
//
// Com CMS_SQLSERVER_DSN ou CMS_MYSQL_DSN definido, usa o SQL Server ou o MySQL;
// a conta precisa de permissão de DDL.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"time"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/migrations"
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
	_ "modernc.org/sqlite"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	program, err := newProgram()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(console.ExitError)
	}
	code := program.Execute(ctx, os.Args[1:], console.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
	stop()
	os.Exit(code)
}

var sqliteOption = console.Option{Name: "sqlite", Help: "Arquivo SQLite sem DSN configurado", Default: "cms-migrations.sqlite"}

func newProgram() (*console.Program, error) {
	program := console.New("migrate")
	commands := []console.Command{
		{Name: "up", Summary: "Aplica as versões pendentes.", Options: []console.Option{sqliteOption},
			Run: withRunner(func(ctx context.Context, r migrate.Runner, _ *sql.DB, _ *console.Invocation) error {
				return r.Apply(ctx)
			})},
		{Name: "down", Summary: "Reverte a última versão aplicada.", Options: []console.Option{sqliteOption},
			Run: withRunner(func(ctx context.Context, r migrate.Runner, _ *sql.DB, _ *console.Invocation) error {
				return r.Rollback(ctx)
			})},
		{Name: "status", Summary: "Lista as versões e o estado de cada uma.", Options: []console.Option{sqliteOption},
			Run: withRunner(status)},
		{Name: "resolve", Summary: "Encerra uma versão interrompida depois de conferir o esquema.",
			Arguments: []console.Argument{{Name: "version", Help: "Número da versão", Required: true}},
			Options: []console.Option{sqliteOption,
				{Name: "applied", Help: "Registra a versão como aplicada", Boolean: true},
				{Name: "pending", Help: "Retira a versão do histórico", Boolean: true}},
			Run: withRunner(resolve)},
		{Name: "inspect", Summary: "Mostra em JSON o esquema de uma tabela lido do banco.",
			Arguments: []console.Argument{{Name: "table", Help: "Tabela", Required: true}},
			Options:   []console.Option{sqliteOption},
			Run: withRunner(func(ctx context.Context, r migrate.Runner, db *sql.DB, i *console.Invocation) error {
				table, err := schema.Inspect(ctx, db, r.Dialect, i.Argument("table"))
				if err != nil {
					return err
				}
				encoder := json.NewEncoder(i.Out())
				encoder.SetIndent("", "  ")
				return encoder.Encode(table)
			})},
	}
	for _, c := range commands {
		if err := program.Register(c); err != nil {
			return nil, err
		}
	}
	return program, nil
}

type action func(context.Context, migrate.Runner, *sql.DB, *console.Invocation) error

func withRunner(run action) func(context.Context, *console.Invocation) error {
	return func(ctx context.Context, invocation *console.Invocation) error {
		dialect, dsn := migrate.SQLite, invocation.Option("sqlite")
		if value := os.Getenv("CMS_SQLSERVER_DSN"); value != "" {
			dialect, dsn = migrate.SQLServer, value
		} else if value := os.Getenv("CMS_MYSQL_DSN"); value != "" {
			dialect, dsn = migrate.MySQL, value
		}
		db, err := sql.Open(string(dialect), dsn)
		if err != nil {
			return err
		}
		defer db.Close()
		versions, err := migrations.All(dialect)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		return run(ctx, migrate.Runner{DB: db, Dialect: dialect, Migrations: versions}, db, invocation)
	}
}

func status(ctx context.Context, runner migrate.Runner, _ *sql.DB, invocation *console.Invocation) error {
	versions, err := runner.Status(ctx)
	if err != nil {
		return err
	}
	for _, v := range versions {
		state := "pendente"
		switch {
		case v.Dirty:
			state = "interrompida"
		case v.Applied:
			state = "aplicada"
		}
		if _, err := fmt.Fprintf(invocation.Out(), "%d\t%s\t%s\n", v.Number, state, v.Name); err != nil {
			return err
		}
	}
	return nil
}

func resolve(ctx context.Context, runner migrate.Runner, _ *sql.DB, invocation *console.Invocation) error {
	version, err := strconv.ParseInt(invocation.Argument("version"), 10, 64)
	if err != nil {
		return fmt.Errorf("versão inválida %q", invocation.Argument("version"))
	}
	applied, pending := invocation.Bool("applied"), invocation.Bool("pending")
	if applied == pending {
		return fmt.Errorf("informe --applied ou --pending")
	}
	return runner.Resolve(ctx, version, applied)
}
