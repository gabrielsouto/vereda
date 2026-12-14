package schema_test

import (
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

func TestForeignKeyOnUpdateDDL(t *testing.T) {
	for _, d := range []migrate.Dialect{migrate.SQLite, migrate.MySQL, migrate.SQLServer, migrate.PostgreSQL} {
		t.Run(string(d), func(t *testing.T) {
			table := volumes()
			table.ForeignKeys[0].OnUpdate = schema.Cascade
			m, err := schema.Migration(1, "foreign key", d, schema.CreateTable(table))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(m.Up[0], "ON DELETE CASCADE ON UPDATE CASCADE") {
				t.Fatalf("DDL: %s", m.Up[0])
			}
			if d == migrate.SQLite {
				return
			}
			m, err = schema.Migration(2, "add foreign key", d, schema.AddForeignKey(table.Name, table.ForeignKeys[0]))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(m.Up[0], "ON UPDATE CASCADE") || !strings.Contains(m.Down[0], "DROP ") {
				t.Fatalf("migration: %+v", m)
			}
		})
	}
}

func TestForeignKeyOnUpdateInvalid(t *testing.T) {
	for _, tc := range []struct {
		d      migrate.Dialect
		action schema.Action
	}{
		{migrate.SQLite, "INVALID"},
		{migrate.MySQL, schema.SetDefault},
		{migrate.SQLServer, schema.Restrict},
	} {
		table := volumes()
		table.ForeignKeys[0].OnUpdate = tc.action
		if _, err := schema.Migration(1, "invalid", tc.d, schema.CreateTable(table)); err == nil {
			t.Fatalf("%s: deveria recusar %s", tc.d, tc.action)
		}
	}
}

func TestForeignKeyOnUpdateDiff(t *testing.T) {
	before, after := volumes(), volumes()
	after.ForeignKeys[0].OnUpdate = schema.NoAction
	ops, err := schema.Diff([]schema.Table{before}, []schema.Table{after})
	if err != nil || len(ops) != 0 {
		t.Fatalf("NO ACTION explícito: %d operações (%v)", len(ops), err)
	}
	if after.ForeignKeys[0].OnUpdate != schema.NoAction {
		t.Fatal("Diff alterou a definição do chamador")
	}
	after.ForeignKeys[0].OnUpdate = schema.Cascade
	ops, err = schema.Diff([]schema.Table{before}, []schema.Table{after})
	if err != nil || len(ops) != 2 {
		t.Fatalf("mudança: %d operações (%v)", len(ops), err)
	}
	m, err := schema.Migration(2, "update", migrate.PostgreSQL, ops...)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Up) != 2 || len(m.Down) != 2 ||
		!strings.Contains(m.Up[0], "DROP CONSTRAINT") ||
		!strings.Contains(m.Up[1], "ON UPDATE CASCADE") ||
		!strings.Contains(m.Down[0], "DROP CONSTRAINT") ||
		strings.Contains(m.Down[1], "ON UPDATE CASCADE") {
		t.Fatalf("migration: %+v", m)
	}
}
