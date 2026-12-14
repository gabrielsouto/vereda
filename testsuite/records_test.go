package testsuite_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/testsuite"
)

type execRecorder struct{ statements []string }

func (r *execRecorder) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, nil
}

func (r *execRecorder) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	r.statements = append(r.statements, query)
	return nil, nil
}

func TestRecords(t *testing.T) {
	records := []testsuite.Record{
		{{Name: "id", Value: 1}, {Name: "title", Value: "Lorem"}},
		{{Name: "title", Value: "Sem id"}},
	}
	for _, tc := range []struct {
		name    string
		dialect orm.Dialect
		first   string
	}{
		{"sqlite", orm.SQLite, "INSERT INTO tags (id, title) VALUES (@id, @title)"},
		{"sqlserver", orm.SQLServer, "SET IDENTITY_INSERT tags ON; INSERT INTO tags (id, title) VALUES (@id, @title); SET IDENTITY_INSERT tags OFF"},
	} {
		db := &execRecorder{}
		if err := testsuite.Records(tc.dialect, "tags", records...)(t.Context(), db); err != nil {
			t.Fatal(err)
		}
		if len(db.statements) != 2 || db.statements[0] != tc.first || db.statements[1] != "INSERT INTO tags (title) VALUES (@title)" {
			t.Errorf("%s: %q", tc.name, db.statements)
		}
	}
	bad := []testsuite.Record{{{Name: "title; DROP", Value: 1}}}
	if err := testsuite.Records(orm.SQLite, "tags", bad...)(t.Context(), &execRecorder{}); err == nil || !strings.Contains(err.Error(), "coluna inválida") {
		t.Fatalf("coluna inválida: %v", err)
	}
	if err := testsuite.Records(orm.SQLite, "tags x")(t.Context(), &execRecorder{}); err == nil {
		t.Fatal("tabela inválida aceita")
	}
}
