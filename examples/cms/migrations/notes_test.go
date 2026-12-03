package migrations_test

import (
	"database/sql"
	"testing"

	"github.com/gabrielsouto/vereda/bake"
	"github.com/gabrielsouto/vereda/examples/cms/migrations"
	"github.com/gabrielsouto/vereda/migrate"
	_ "modernc.org/sqlite"
)

func TestNotesMigrations(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: migrations.Notes(migrate.SQLite)}
	status := func(first, second bool) {
		t.Helper()
		state, err := runner.Status(ctx)
		if err != nil || len(state) != 2 || state[0].Applied != first || state[1].Applied != second {
			t.Fatalf("histórico esperado (%v, %v), recebi %v (%v)", first, second, state, err)
		}
	}
	status(false, false)
	for range 2 {
		if err := runner.Apply(ctx); err != nil {
			t.Fatal(err)
		}
	}
	status(true, true)
	if _, err := db.ExecContext(ctx, "INSERT INTO notes (title) VALUES ('Nota fictícia')"); err != nil {
		t.Fatal(err)
	}
	schema, err := bake.Introspect(ctx, db, "sqlite", "notes")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bake.Generate("example.org/cms", schema); err != nil {
		t.Fatal(err)
	}
	if err := runner.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	status(true, false)
	var title string
	if err := db.QueryRowContext(ctx, "SELECT title FROM notes").Scan(&title); err != nil || title != "Nota fictícia" {
		t.Fatalf("reverter a segunda versão perdeu a nota: %q (%v)", title, err)
	}
	if _, err := db.ExecContext(ctx, "SELECT description FROM notes"); err == nil {
		t.Fatal("a coluna da versão 2 continuou no esquema")
	}
	if err := runner.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	status(false, false)
	if _, err := db.ExecContext(ctx, "SELECT id FROM notes"); err == nil {
		t.Fatal("a tabela da versão 1 continuou no esquema")
	}
}

func TestNotesMigrationReverteComandosAposFalha(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	versions := migrations.Notes(migrate.SQLite)
	versions[1].Up = append(versions[1].Up, "ALTER TABLE tabela_ausente ADD exemplo INTEGER")
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: versions}
	if err := runner.Apply(ctx); err == nil {
		t.Fatal("o comando inválido deve impedir a aplicação")
	}
	state, err := runner.Status(ctx)
	if err != nil || len(state) != 2 || state[0].Applied || state[1].Applied || state[1].Dirty {
		t.Fatalf("a aplicação revertida deixou histórico: %v (%v)", state, err)
	}
	if _, err := db.ExecContext(ctx, "SELECT id FROM notes"); err == nil {
		t.Fatal("a tabela da aplicação revertida continuou no banco")
	}
}
