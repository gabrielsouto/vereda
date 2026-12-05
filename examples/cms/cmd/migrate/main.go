// Comando de migrations do CMS, como o bin/cake migrations do CakePHP:
//
//	go run ./cmd/migrate status --sqlite notas.sqlite
//	go run ./cmd/migrate up                    # aplica as versões pendentes
//	go run ./cmd/migrate down                  # reverte a última versão
//	go run ./cmd/migrate reset --dry-run       # tabelas que o reset removeria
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
	changeOptions := []console.Option{
		sqliteOption,
		{Name: "target", Short: "t", Help: "Versão-alvo"},
		{Name: "count", Short: "k", Help: "Número de migrations"},
		{Name: "dry-run", Short: "x", Help: "Exibe o SQL da operação sem executá-lo", Boolean: true},
		{Name: "fake", Help: "Atualiza apenas o histórico", Boolean: true},
	}
	commands := []console.Command{
		{Name: "up", Summary: "Aplica as versões pendentes.", Options: changeOptions, Run: withRunner(change(false))},
		{Name: "down", Summary: "Reverte a última versão aplicada.", Options: changeOptions, Run: withRunner(change(true))},
		// Os mesmos comandos com os nomes do plugin Migrations do CakePHP.
		{Name: "migrate", Summary: "Aplica as versões pendentes (como migrations migrate).", Options: changeOptions, Run: withRunner(change(false))},
		{Name: "rollback", Summary: "Reverte a última versão aplicada (como migrations rollback).", Options: changeOptions, Run: withRunner(change(true))},
		{Name: "reset", Summary: "Remove todas as tabelas e reaplica as migrations.",
			Options: []console.Option{sqliteOption,
				{Name: "dry-run", Short: "x", Help: "Lista as tabelas que seriam removidas sem alterar a base", Boolean: true},
				{Name: "quiet", Short: "q", Help: "Não pergunta antes de apagar os dados", Boolean: true}},
			Run: withRunner(reset)},
		{Name: "status", Summary: "Lista as versões e o estado de cada uma.", Options: []console.Option{sqliteOption},
			Run: withRunner(status)},
		{Name: "dump", Summary: "Exporta o esquema atual em JSON.", Options: []console.Option{sqliteOption},
			Run: withRunner(func(ctx context.Context, r migrate.Runner, db *sql.DB, i *console.Invocation) error {
				tables, err := schema.Snapshot(ctx, db, r.Dialect)
				if err != nil {
					return err
				}
				encoder := json.NewEncoder(i.Out())
				encoder.SetIndent("", "  ")
				return encoder.Encode(tables)
			})},
		{Name: "mark_migrated", Summary: "Registra migrations aplicadas fora do runner.",
			Options: []console.Option{sqliteOption,
				{Name: "target", Short: "t", Help: "Versão-alvo"},
				{Name: "only", Short: "o", Help: "Registra somente a versão-alvo", Boolean: true},
				{Name: "exclude", Short: "x", Help: "Registra até antes da versão-alvo", Boolean: true}},
			Run: withRunner(markMigrated)},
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

func change(reverse bool) action {
	return func(ctx context.Context, r migrate.Runner, _ *sql.DB, invocation *console.Invocation) error {
		options := migrate.ChangeOptions{Reverse: reverse, Fake: invocation.Bool("fake")}
		target, err := targetVersion(invocation, reverse)
		if err != nil {
			return err
		}
		options.Target = target
		if raw := invocation.Option("count"); raw != "" {
			if invocation.Option("target") != "" {
				return fmt.Errorf("informe --target ou --count")
			}
			value, err := strconv.Atoi(raw)
			if err != nil || value < 1 {
				return fmt.Errorf("quantidade inválida %q", raw)
			}
			options.Count = value
		} else if reverse && invocation.Option("target") == "" {
			options.Count = 1
		}
		if invocation.Bool("dry-run") {
			plan, err := r.Preview(ctx, options)
			if err != nil {
				return err
			}
			for _, statement := range plan {
				if _, err := fmt.Fprintln(invocation.Out(), statement); err != nil {
					return err
				}
			}
			return nil
		}
		return r.Change(ctx, options)
	}
}

func targetVersion(i *console.Invocation, allowZero bool) (int64, error) {
	raw := i.Option("target")
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 || value == 0 && !allowZero {
		return 0, fmt.Errorf("versão-alvo inválida %q", raw)
	}
	return value, nil
}

func markMigrated(ctx context.Context, r migrate.Runner, _ *sql.DB, i *console.Invocation) error {
	target, err := targetVersion(i, false)
	if err != nil {
		return err
	}
	return r.MarkMigrated(ctx, migrate.MarkOptions{Target: target, Only: i.Bool("only"), Exclude: i.Bool("exclude")})
}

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

// reset segue "migrations reset": lista as tabelas, pede confirmação (y/n,
// padrão n) e só então remove tudo e reaplica as migrations.
func reset(ctx context.Context, runner migrate.Runner, _ *sql.DB, invocation *console.Invocation) error {
	dryRun := invocation.Bool("dry-run")
	out := invocation.Out()
	if dryRun {
		fmt.Fprintln(out, "DRY-RUN: nenhuma alteração será feita")
	}
	tables, err := runner.Reset(ctx, true)
	if err != nil {
		return err
	}
	if len(tables) == 0 {
		fmt.Fprintln(out, "Nenhuma tabela para remover.")
	} else {
		fmt.Fprintln(out, "As tabelas a seguir serão removidas:")
		for _, table := range tables {
			fmt.Fprintln(out, "  - "+table)
		}
	}
	if dryRun {
		fmt.Fprintf(out, "DRY-RUN: removeria %d tabela(s) e reaplicaria todas as migrations.\n", len(tables))
		return nil
	}
	if len(tables) > 0 && !invocation.Bool("quiet") {
		answer, err := invocation.Ask("Todos os dados serão apagados. Deseja continuar? (y/n) [n] ")
		if err != nil {
			return err
		}
		if answer != "y" {
			fmt.Fprintln(out, "Reset cancelado.")
			return nil
		}
	}
	if _, err := runner.Reset(ctx, false); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%d tabela(s) removida(s); migrations reaplicadas.\n", len(tables))
	return err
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
