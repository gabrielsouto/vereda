package migrations_test

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

func rebuildVersions(t *testing.T, before, after schema.Table, initial ...schema.Operation) []migrate.Migration {
	t.Helper()
	initial = append(initial, schema.CreateTable(before))
	v1, err := schema.Migration(1, "initial", migrate.SQLite, initial...)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := schema.Migration(2, "rebuild", migrate.SQLite, schema.RebuildSQLiteTable(before, after))
	if err != nil {
		t.Fatal(err)
	}
	return []migrate.Migration{v1, v2}
}

func TestRebuildSQLitePreservesRowsAndIndexes(t *testing.T) {
	ctx, db := t.Context(), openSQLite(t)
	before, after := volumes(), volumes()
	after.Columns[2].Length = 200
	after.Columns[2].Null = true
	r := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: rebuildVersions(t, before, after, schema.CreateTable(shelves()))}
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	if err := r.Change(ctx, migrate.ChangeOptions{Target: 1}); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"INSERT INTO shelves (id, code) VALUES (1, 'A')",
		"INSERT INTO volumes (id, shelf_id, title, available, copies) VALUES (7, 1, 'Book', 1, 2)",
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want schema.Table) {
		t.Helper()
		got, err := schema.Inspect(ctx, db, migrate.SQLite, want.Name)
		if err != nil {
			t.Fatal(err)
		}
		ops, err := schema.Diff([]schema.Table{want}, []schema.Table{got})
		if err != nil || len(ops) != 0 {
			t.Fatalf("schema: %+v; diff %d (%v)", got, len(ops), err)
		}
		var title string
		var copies int
		if err := db.QueryRowContext(ctx, "SELECT title, copies FROM volumes WHERE id=7").Scan(&title, &copies); err != nil || title != "Book" || copies != 2 {
			t.Fatalf("registro: %s %d (%v)", title, copies, err)
		}
		if _, err := db.ExecContext(ctx, "INSERT INTO volumes (shelf_id, title, available, copies) VALUES (1, 'Book', 1, 1)"); err == nil {
			t.Fatal("índice único não preservado")
		}
	}
	if err := r.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	check(after)
	if err := r.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	check(before)
}

func TestRebuildSQLiteRollbackOnNull(t *testing.T) {
	ctx, db := t.Context(), openSQLite(t)
	before, after := shelves(), shelves()
	before.Columns[1].Null = true
	r := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: rebuildVersions(t, before, after)}
	if err := r.Change(ctx, migrate.ChangeOptions{Target: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO shelves (id, code) VALUES (1, NULL)"); err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(ctx); err == nil {
		t.Fatal("NOT NULL deveria recusar registro existente")
	}
	var code sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT code FROM shelves WHERE id=1").Scan(&code); err != nil || code.Valid {
		t.Fatalf("registro perdido: %+v (%v)", code, err)
	}
	state, err := r.Status(ctx)
	if err != nil || len(state) != 2 || state[1].Applied || state[1].Dirty {
		t.Fatalf("histórico: %+v (%v)", state, err)
	}
}

func TestRebuildSQLiteRejectsUnsafeDependencies(t *testing.T) {
	for _, tc := range []struct {
		name string
		sql  []string
	}{
		{"incoming foreign key", []string{
			"CREATE TABLE child (id INTEGER PRIMARY KEY, parent INTEGER REFERENCES shelves(id) ON DELETE CASCADE)",
			"INSERT INTO child (id,parent) VALUES (1,1)",
		}},
		{"trigger", []string{
			"CREATE TRIGGER audit_shelves AFTER UPDATE ON shelves BEGIN SELECT 1; END",
		}},
		{"unknown index", []string{
			"CREATE INDEX extra_shelves ON shelves(code)",
		}},
		{"extra column", []string{
			"ALTER TABLE shelves ADD COLUMN extra TEXT",
			"UPDATE shelves SET extra = 'preserve'",
		}},
		{"temporary trigger", []string{
			"CREATE TEMP TRIGGER temp_audit AFTER UPDATE ON main.shelves BEGIN SELECT 1; END",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, db := t.Context(), openSQLite(t)
			before, after := shelves(), shelves()
			after.Columns[1].Length = 30
			r := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: rebuildVersions(t, before, after)}
			if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
				t.Fatal(err)
			}
			if err := r.Change(ctx, migrate.ChangeOptions{Target: 1}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO shelves (id, code) VALUES (1,'A')"); err != nil {
				t.Fatal(err)
			}
			// O bloqueio usa NOT NULL, inclusive com CHECK desabilitado.
			if _, err := db.ExecContext(ctx, "PRAGMA ignore_check_constraints = ON"); err != nil {
				t.Fatal(err)
			}
			for _, stmt := range tc.sql {
				if _, err := db.ExecContext(ctx, stmt); err != nil {
					t.Fatal(err)
				}
			}
			if err := r.Apply(ctx); err == nil || !strings.Contains(err.Error(), "vereda_rebuild_safe") {
				t.Fatalf("recriação deveria recusar dependência: %v", err)
			}
			var count int
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM shelves").Scan(&count); err != nil || count != 1 {
				t.Fatalf("registros: %d (%v)", count, err)
			}
			if tc.name == "incoming foreign key" {
				if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM child").Scan(&count); err != nil || count != 1 {
					t.Fatalf("filho perdido: %d (%v)", count, err)
				}
			}
		})
	}
}

func TestRebuildSQLiteChecksForeignKeysWhenDisabled(t *testing.T) {
	ctx, db := t.Context(), openSQLite(t)
	before, after := volumes(), volumes()
	before.ForeignKeys = nil
	r := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: rebuildVersions(t, before, after, schema.CreateTable(shelves()))}
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		t.Fatal(err)
	}
	if err := r.Change(ctx, migrate.ChangeOptions{Target: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO volumes (shelf_id, title, available, copies) VALUES (99, 'Orphan', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(ctx); err == nil || !strings.Contains(err.Error(), "vereda_rebuild_safe") {
		t.Fatalf("chave inválida deveria abortar a recriação: %v", err)
	}
	got, err := schema.Inspect(ctx, db, migrate.SQLite, "volumes")
	if err != nil || len(got.ForeignKeys) != 0 {
		t.Fatalf("a definição original deveria permanecer: %+v (%v)", got, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM volumes").Scan(&count); err != nil || count != 1 {
		t.Fatalf("registro perdido: %d (%v)", count, err)
	}
}

func TestRebuildSQLiteFromDialectDiff(t *testing.T) {
	ctx, db := t.Context(), openSQLite(t)
	parent, before, after := shelves(), volumes(), volumes()
	after.Columns[2].Length = 200
	after.Columns[2].Null = true
	after.ForeignKeys[0].OnUpdate = schema.Cascade
	v1, err := schema.Migration(1, "initial", migrate.SQLite, schema.CreateTable(parent), schema.CreateTable(before))
	if err != nil {
		t.Fatal(err)
	}
	ops, err := schema.DiffForDialect(migrate.SQLite, []schema.Table{parent, before}, []schema.Table{parent, after})
	if err != nil || len(ops) != 1 {
		t.Fatalf("diff: %d operações (%v)", len(ops), err)
	}
	v2, err := schema.Migration(2, "diff", migrate.SQLite, ops...)
	if err != nil {
		t.Fatal(err)
	}
	r := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: []migrate.Migration{v1, v2}}
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	if err := r.Change(ctx, migrate.ChangeOptions{Target: 1}); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"INSERT INTO shelves (id, code) VALUES (1, 'A')",
		"INSERT INTO volumes (id, shelf_id, title, available, copies) VALUES (7, 1, 'Book', 1, 2)",
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE shelves SET id=2 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	var id int
	if err := db.QueryRowContext(ctx, "SELECT shelf_id FROM volumes WHERE id=7").Scan(&id); err != nil || id != 2 {
		t.Fatalf("FK: %d (%v)", id, err)
	}
	if err := r.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "SELECT shelf_id FROM volumes WHERE id=7").Scan(&id); err != nil || id != 2 {
		t.Fatalf("rollback: %d (%v)", id, err)
	}
}

func TestRebuildSQLiteRejectsUnmodeledCheck(t *testing.T) {
	ctx, db := t.Context(), openSQLite(t)
	before, after := shelves(), shelves()
	after.Columns[1].Length = 40
	v1, err := schema.Migration(1, "initial", migrate.SQLite, schema.CreateTable(before))
	if err != nil {
		t.Fatal(err)
	}
	v1.Up[0] = strings.TrimSuffix(v1.Up[0], ")") + ", CHECK (length(code) > 0))"
	v2, err := schema.Migration(2, "rebuild", migrate.SQLite, schema.RebuildSQLiteTable(before, after))
	if err != nil {
		t.Fatal(err)
	}
	r := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: []migrate.Migration{v1, v2}}
	if err := r.Change(ctx, migrate.ChangeOptions{Target: 1}); err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(ctx); err == nil {
		t.Fatal("CHECK não modelado deveria impedir recriação")
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO shelves(code) VALUES ('')"); err == nil {
		t.Fatal("CHECK original perdido")
	}
}
