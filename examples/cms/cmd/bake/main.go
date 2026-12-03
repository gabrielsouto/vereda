// Comando bake do CMS, como o bin/cake bake do CakePHP:
//
//	go run ./cmd/bake all tags          # lê o esquema do SQLite da demonstração
//	go run ./cmd/bake all tags -force   # sobrescreve arquivos existentes
//
// Com CMS_SQLSERVER_DSN ou CMS_MYSQL_DSN definido, o esquema vem do SQL Server ou do MySQL.
// O gerador fica no framework (github.com/gabrielsouto/vereda/bake); este comando só abre a
// conexão com os drivers da aplicação e grava os arquivos.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gabrielsouto/vereda/bake"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/microsoft/go-mssqldb"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "bake:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) < 2 || args[0] != "all" {
		return fmt.Errorf("uso: bake all <tabela> [-force] [-dir caminho]")
	}
	table := args[1]
	flags := flag.NewFlagSet("bake", flag.ContinueOnError)
	force := flags.Bool("force", false, "sobrescreve arquivos existentes")
	dir := flags.String("dir", ".", "raiz da aplicação (onde está o go.mod)")
	sqlitePath := flags.String("sqlite", "", "arquivo SQLite para introspecção")
	if err := flags.Parse(args[2:]); err != nil {
		return err
	}
	module, err := modulePath(filepath.Join(*dir, "go.mod"))
	if err != nil {
		return err
	}

	ctx := context.Background()
	var db *sql.DB
	dialect := "sqlite"
	if dsn := os.Getenv("CMS_SQLSERVER_DSN"); dsn != "" {
		db, err = sql.Open("sqlserver", dsn)
		dialect = "sqlserver"
	} else if dsn := os.Getenv("CMS_MYSQL_DSN"); dsn != "" {
		db, err = sql.Open("mysql", dsn)
		dialect = "mysql"
	} else if *sqlitePath != "" {
		db, err = sql.Open("sqlite", *sqlitePath)
	} else {
		db, err = data.Demo(ctx)
	}
	if err != nil {
		return err
	}
	defer db.Close()

	schema, err := bake.Introspect(ctx, db, dialect, table)
	if err != nil {
		return err
	}
	files, err := bake.Generate(module, schema)
	if err != nil {
		return err
	}
	for _, f := range files {
		target := filepath.Join(*dir, filepath.FromSlash(f.Path))
		if _, err := os.Stat(target); err == nil && !*force {
			fmt.Printf("mantido   %s (use -force para sobrescrever)\n", f.Path)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, f.Content, 0o644); err != nil {
			return err
		}
		fmt.Printf("gerado    %s\n", f.Path)
	}
	return nil
}

func modulePath(goMod string) (string, error) {
	content, err := os.ReadFile(goMod)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(content), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", fmt.Errorf("module não encontrado em %s", goMod)
}
