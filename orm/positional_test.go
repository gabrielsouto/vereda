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
