package orm

import (
	"database/sql"
	"reflect"
	"testing"
)

func TestRebind(t *testing.T) {
	q, args, err := rebind("SELECT 1 FROM tags WHERE title = @title AND id <> @pk OR title = @title",
		[]any{sql.Named("pk", 3), sql.Named("title", "go")})
	if err != nil || q != "SELECT 1 FROM tags WHERE title = ? AND id <> ? OR title = ?" ||
		!reflect.DeepEqual(args, []any{"go", 3, "go"}) {
		t.Fatalf("rebind: %q %v %v", q, args, err)
	}
	if _, _, err := rebind("SELECT @falta", []any{sql.Named("outro", 1)}); err == nil {
		t.Fatal("parâmetro sem valor deveria falhar")
	}
	if q, args, _ := rebind("SELECT 1", nil); q != "SELECT 1" || args != nil {
		t.Fatal("sem parâmetros, nada muda")
	}
}

func TestRebindMySQLQuoting(t *testing.T) {
	query := "SELECT '@literal?', \"@quoted\", " + "\x60@column\x60, @@version, @id, @id" +
		" /* @ignored ? */ -- @comment\n# @line\nWHERE value = @value"
	want := "SELECT '@literal?', \"@quoted\", " + "\x60@column\x60, @@version, ?, ?" +
		" /* @ignored ? */ -- @comment\n# @line\nWHERE value = ?"
	got, args, err := rebind(query, []any{sql.Named("value", "x"), sql.Named("id", 7)})
	if err != nil || got != want || !reflect.DeepEqual(args, []any{7, 7, "x"}) {
		t.Fatalf("rebind: %q %v %v", got, args, err)
	}
	for _, query := range []string{
		"SELECT 'it''s @literal', @id",
		"SELECT 'it\\'s @literal', @id",
		"SELECT 1--2 + @id",
	} {
		got, args, err := rebind(query, []any{sql.Named("id", 7)})
		if err != nil || got != query[:len(query)-3]+"?" || !reflect.DeepEqual(args, []any{7}) {
			t.Fatalf("rebind: %q %v %v", got, args, err)
		}
	}
	for _, query := range []string{"SELECT @id, ?", "SELECT 'unterminated @id", "SELECT @id /*"} {
		if _, _, err := rebind(query, []any{sql.Named("id", 7)}); err == nil {
			t.Fatalf("consulta inválida aceita: %s", query)
		}
	}
}
