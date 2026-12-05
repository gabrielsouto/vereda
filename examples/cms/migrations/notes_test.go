package migrations_test

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/bake"
	"github.com/gabrielsouto/vereda/examples/cms/migrations"
	"github.com/gabrielsouto/vereda/migrate"
	_ "modernc.org/sqlite"
)

func TestPlanoEHistoricoDeMigrations(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	versions := migrations.Notes(migrate.SQLite)
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: versions}
	target := migrate.ChangeOptions{Target: versions[0].Version}
	plan, err := runner.Preview(ctx, target)
	if err != nil || !slices.Equal(plan, versions[0].Up) {
		t.Fatalf("preview: %v, %v", plan, err)
	}
	var tables int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'").Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("preview alterou o banco: %d, %v", tables, err)
	}
	checkStatus := func(first, second bool) {
		t.Helper()
		state, err := runner.Status(ctx)
		if err != nil || len(state) != 2 || state[0].Applied != first || state[1].Applied != second {
			t.Fatalf("histórico %v, erro %v", state, err)
		}
	}
	if err := runner.Change(ctx, migrate.ChangeOptions{Count: 1}); err != nil {
		t.Fatal(err)
	}
	checkStatus(true, false)
	fake := migrate.ChangeOptions{Fake: true, Count: 1}
	plan, err = runner.Preview(ctx, fake)
	if err != nil || len(plan) != 1 || !strings.HasPrefix(plan[0], "INSERT INTO vereda_schema_versions") {
		t.Fatalf("preview fake: %v, %v", plan, err)
	}
	if err := runner.Change(ctx, fake); err != nil {
		t.Fatal(err)
	}
	checkStatus(true, true)
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_table_info('notes') WHERE name = 'description'").Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("fake executou DDL: %d, %v", tables, err)
	}
	if err := runner.Change(ctx, migrate.ChangeOptions{Reverse: true, Target: versions[0].Version, Fake: true}); err != nil {
		t.Fatal(err)
	}
	checkStatus(true, false)
	if err := runner.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if err := runner.Change(ctx, migrate.ChangeOptions{Reverse: true, Target: versions[0].Version}); err != nil {
		t.Fatal(err)
	}
	checkStatus(true, false)
}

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
