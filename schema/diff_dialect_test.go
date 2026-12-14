package schema_test

import (
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

func TestDiffForDialectSQLite(t *testing.T) {
	before, after := volumes(), volumes()
	after.Columns[2].Null = true
	after.ForeignKeys[0].OnUpdate = schema.Cascade
	ops, err := schema.DiffForDialect(migrate.SQLite, []schema.Table{before}, []schema.Table{after})
	if err != nil || len(ops) != 1 {
		t.Fatalf("diff: %d (%v)", len(ops), err)
	}
	m, err := schema.Migration(1, "diff", migrate.SQLite, ops...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(m.Up, "\n"), "ON UPDATE CASCADE") {
		t.Fatalf("migration: %+v", m)
	}
	ops, err = schema.DiffForDialect(migrate.PostgreSQL, []schema.Table{before}, []schema.Table{after})
	if err != nil || len(ops) != 3 {
		t.Fatalf("PostgreSQL: %d (%v)", len(ops), err)
	}
}

func TestDiffForDialectRejectsUnsafeSQLitePlan(t *testing.T) {
	before, after := volumes(), volumes()
	after.Columns[2].Null = true
	child := schema.Table{
		Name: "child", Columns: []schema.Column{schema.ID(), {Name: "volume_id", Type: schema.Integer}},
		PrimaryKey: []string{"id"},
		ForeignKeys: []schema.ForeignKey{{Name: "child_fk", Columns: []string{"volume_id"}, References: "volumes", ReferencedColumns: []string{"id"}}},
	}
	for _, target := range [][]schema.Table{{after, child}, {after}} {
		if _, err := schema.DiffForDialect(migrate.SQLite, []schema.Table{before, child}, target); err == nil {
			t.Fatal("plano inseguro aceito")
		}
	}
	if _, err := schema.DiffForDialect("unknown", nil, nil); err == nil {
		t.Fatal("dialeto desconhecido aceito")
	}
}
