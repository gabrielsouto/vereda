package migrations_test

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/orm"
)

func TestSavepointsSQLite(t *testing.T) {
	ctx, db := t.Context(), openSQLite(t)
	if _, err := db.ExecContext(ctx, "CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT UNIQUE)"); err != nil {
		t.Fatal(err)
	}
	if err := orm.WithSavepoint(ctx, db, migrate.SQLite, func(orm.Queryer) error { return nil }); !errors.Is(err, orm.ErrTransactionRequired) {
		t.Fatalf("pool deveria ser recusado: %v", err)
	}
	discard := errors.New("descartar etapa")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := orm.Transaction(ctx, orm.LogQueries(db, logger), func(tx orm.Queryer) error {
		insert := func(id int, name string) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO items VALUES (?, ?)", id, name)
			return err
		}
		if err := insert(1, "outer"); err != nil {
			return err
		}
		err := orm.WithSavepoint(ctx, tx, migrate.SQLite, func(orm.Queryer) error {
			if err := insert(2, "discard"); err != nil {
				return err
			}
			return discard
		})
		if !errors.Is(err, discard) {
			return errors.New("erro de etapa não preservado")
		}
		err = orm.WithSavepoint(ctx, tx, migrate.SQLite, func(orm.Queryer) error {
			if err := insert(3, "retained"); err != nil {
				return err
			}
			err := orm.WithSavepoint(ctx, tx, migrate.SQLite, func(orm.Queryer) error {
				if err := insert(4, "nested"); err != nil {
					return err
				}
				return discard
			})
			if !errors.Is(err, discard) {
				return errors.New("erro da etapa aninhada não preservado")
			}
			return nil
		})
		if err != nil {
			return err
		}
		err = orm.WithSavepoint(ctx, tx, migrate.SQLite, func(orm.Queryer) error {
			if err := insert(5, "another"); err != nil {
				return err
			}
			return insert(6, "outer")
		})
		if err == nil {
			return errors.New("restrição UNIQUE deveria falhar")
		}
		return insert(7, "after")
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := db.QueryContext(ctx, "SELECT name FROM items ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "outer,retained,after" {
		t.Fatalf("registros: %v", names)
	}
}

func TestSavepointPanicSQLite(t *testing.T) {
	ctx, db := t.Context(), openSQLite(t)
	if _, err := db.ExecContext(ctx, "CREATE TABLE items (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	func() {
		defer func() {
			if recover() != "fixture panic" {
				t.Error("panic não preservado")
			}
		}()
		_ = orm.WithSavepoint(ctx, tx, migrate.SQLite, func(q orm.Queryer) error {
			if _, err := q.ExecContext(ctx, "INSERT INTO items VALUES (1)"); err != nil {
				t.Fatal(err)
			}
			panic("fixture panic")
		})
	}()
	if _, err := tx.ExecContext(ctx, "INSERT INTO items VALUES (2)"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var count, id int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*), MIN(id) FROM items").Scan(&count, &id); err != nil || count != 1 || id != 2 {
		t.Fatalf("rollback do panic: %d %d (%v)", count, id, err)
	}
}
