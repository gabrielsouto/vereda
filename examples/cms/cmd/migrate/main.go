// Comando de exemplo para aplicar, consultar e reverter migrations.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/gabrielsouto/vereda/examples/cms/migrations"
	"github.com/gabrielsouto/vereda/migrate"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
	_ "modernc.org/sqlite"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("uso: migrate (up|status|down) [-sqlite caminho]")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	sqlitePath := flags.String("sqlite", "cms-migrations.sqlite", "arquivo SQLite para a demonstração")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("argumentos inesperados: %v", flags.Args())
	}
	dialect, dsn := migrate.SQLite, *sqlitePath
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

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	runner := migrate.Runner{DB: db, Dialect: dialect, Migrations: migrations.Notes(dialect)}
	switch args[0] {
	case "up":
		return runner.Apply(ctx)
	case "down":
		return runner.Rollback(ctx)
	case "status":
		versions, err := runner.Status(ctx)
		if err != nil {
			return err
		}
		for _, v := range versions {
			status := "pendente"
			switch {
			case v.Dirty:
				status = "interrompida"
			case v.Applied:
				status = "aplicada"
			}
			fmt.Printf("%d\t%s\t%s\n", v.Number, status, v.Name)
		}
		return nil
	default:
		return fmt.Errorf("comando desconhecido %q", args[0])
	}
}
