// Package data guarda o esquema, os dados fictícios e as migrações do CMS, e
// monta o banco SQLite em memória da demonstração e dos testes.
package data

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

//go:embed seed.sql
var seed string

// Migrações do SQLite, aplicadas em ordem de nome depois do esquema e dos dados.
//
//go:embed sqlite/*.sql
var sqliteMigrations embed.FS

// Demo cria um banco SQLite em memória com o esquema, os dados e as migrações.
func Demo(ctx context.Context) (*sql.DB, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	// Em SQLite, cada conexão com :memory: teria um banco próprio.
	db.SetMaxOpenConns(1)
	statements := []string{"PRAGMA foreign_keys = ON", schema, seed}
	names, err := fs.Glob(sqliteMigrations, "sqlite/*.sql")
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
