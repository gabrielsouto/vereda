package orm_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

// recorder guarda os comandos que chegaram à conexão do contexto.
type recorder struct {
	seen  []string
	begun int
}

func (r *recorder) QueryContext(_ context.Context, query string, _ ...any) (*sql.Rows, error) {
	r.seen = append(r.seen, query)
	return nil, nil
}

func (r *recorder) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	r.seen = append(r.seen, query)
	return nil, nil
}

func (r *recorder) BeginQueryer(context.Context) (orm.Queryer, *sql.Tx, error) {
	r.begun++
	return r, nil, nil
}

func TestContextQueryer(t *testing.T) {
	q := orm.ContextQueryer("default")
	if _, err := q.ExecContext(t.Context(), "SELECT 1"); err == nil || !strings.Contains(err.Error(), `"default"`) {
		t.Fatalf("sem conexão no contexto: %v", err)
	}
	conn := &recorder{}
	ctx := orm.WithConnections(t.Context(), orm.Connections{"default": {Queries: conn, Dialect: orm.SQLite, Driver: "sqlite"}})
	if _, err := q.ExecContext(ctx, "INSERT 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.QueryContext(ctx, "SELECT 2"); err != nil {
		t.Fatal(err)
	}
	if err := orm.Transaction(ctx, q, func(tx orm.Queryer) error {
		_, err := tx.ExecContext(ctx, "UPDATE 3")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(conn.seen, ",") != "INSERT 1,SELECT 2,UPDATE 3" || conn.begun != 1 {
		t.Fatalf("comandos %v, transações %d", conn.seen, conn.begun)
	}
}
