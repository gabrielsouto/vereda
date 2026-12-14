package migrations_test

import (
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

func TestForeignKeyOnUpdateSQLite(t *testing.T) {
	ctx := t.Context()
	db := openSQLite(t)
	parent, child := shelves(), volumes()
	child.ForeignKeys[0].OnDelete = schema.Restrict
	child.ForeignKeys[0].OnUpdate = schema.Cascade
	m, err := schema.Migration(1, "foreign key update", migrate.SQLite, schema.CreateTable(parent), schema.CreateTable(child))
	if err != nil {
		t.Fatal(err)
	}
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: []migrate.Migration{m}}
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	if err := runner.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"INSERT INTO shelves (id, code) VALUES (1, 'A')",
		"INSERT INTO volumes (shelf_id, title, available, copies) VALUES (1, 'A', 1, 1)",
		"UPDATE shelves SET id = 2 WHERE id = 1",
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	var id int
	if err := db.QueryRowContext(ctx, "SELECT shelf_id FROM volumes").Scan(&id); err != nil || id != 2 {
		t.Fatalf("cascata: %d (%v)", id, err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM shelves WHERE id = 2"); err == nil {
		t.Fatal("ON DELETE RESTRICT deveria impedir a exclusão")
	}
	got, err := schema.Snapshot(ctx, db, migrate.SQLite, child.Name)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].ForeignKeys) != 1 {
		t.Fatalf("snapshot: %+v", got)
	}
	fk := got[0].ForeignKeys[0]
	if fk.OnUpdate != schema.Cascade || fk.OnDelete != schema.Restrict {
		t.Fatalf("chave: %+v", fk)
	}
	ops, err := schema.Diff([]schema.Table{child}, got)
	if err != nil || len(ops) != 0 {
		t.Fatalf("diff: %d operações (%v)", len(ops), err)
	}
}
