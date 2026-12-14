package schema_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

func TestRebuildSQLiteDDL(t *testing.T) {
	before, after := volumes(), volumes()
	after.Columns[2].Length = 200
	after.Columns[2].Null = true
	m, err := schema.Migration(2, "rebuild", migrate.SQLite, schema.RebuildSQLiteTable(before, after))
	if err != nil {
		t.Fatal(err)
	}
	up, down := strings.Join(m.Up, "\n"), strings.Join(m.Down, "\n")
	for _, want := range []string{
		"pragma_foreign_key_list",
		"vereda_rebuild_safe",
		"\"title\" VARCHAR(200) NULL",
		"DROP TABLE main.\"volumes\"",
		"RENAME TO \"volumes\"",
		"CREATE UNIQUE INDEX \"volumes_shelf_title_unique\"",
	} {
		if !strings.Contains(up, want) {
			t.Errorf("DDL não contém %q:\n%s", want, up)
		}
	}
	if !strings.Contains(down, "\"title\" VARCHAR(150) NOT NULL") {
		t.Fatalf("Down: %s", down)
	}
}

func TestRebuildSQLiteInvalid(t *testing.T) {
	before, after := volumes(), volumes()
	after.Columns[2].Name = "new_title"
	after.Indexes[1].Columns = []string{"shelf_id", "new_title"}
	if _, err := schema.Migration(2, "rename", migrate.SQLite, schema.RebuildSQLiteTable(before, after)); err == nil {
		t.Fatal("deveria recusar mudança de nome")
	}
	after = volumes()
	after.Columns = slices.Clone(after.Columns[:len(after.Columns)-1])
	if _, err := schema.Migration(2, "drop", migrate.SQLite, schema.RebuildSQLiteTable(before, after)); err == nil {
		t.Fatal("deveria recusar remoção de coluna")
	}
	if _, err := schema.Migration(2, "dialect", migrate.PostgreSQL, schema.RebuildSQLiteTable(before, before)); err == nil {
		t.Fatal("deveria recusar outro dialeto")
	}
}
