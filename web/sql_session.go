package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gabrielsouto/vereda/migrate"
)

// SQLSessionStore persiste valores tipados na tabela sessions do esqueleto.
// O chamador continua responsável pelo ciclo de vida da conexão.
type SQLSessionStore[T any] struct {
	db      *sql.DB
	dialect migrate.Dialect
}

func NewSQLSessionStore[T any](db *sql.DB, dialect migrate.Dialect) (*SQLSessionStore[T], error) {
	if db == nil {
		return nil, errors.New("web: sessão SQL exige conexão")
	}
	switch dialect {
	case migrate.SQLite, migrate.MySQL, migrate.SQLServer:
		return &SQLSessionStore[T]{db: db, dialect: dialect}, nil
	default:
		return nil, fmt.Errorf("web: dialeto de sessão SQL desconhecido %q", dialect)
	}
}

// Check verifica a tabela e as colunas usadas pelo store durante o bootstrap.
func (s *SQLSessionStore[T]) Check(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, "SELECT id, data, expires, created, modified FROM sessions WHERE 1 = 0")
	if err != nil {
		return fmt.Errorf("web: esquema de sessão SQL: %w", err)
	}
	return rows.Close()
}

func (s *SQLSessionStore[T]) Put(ctx context.Context, key string, value T, expires time.Time) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("web: codificar sessão: %w", err)
	}
	now := time.Now().UTC()
	if s.dialect == migrate.SQLServer {
		// A transação retém o bloqueio do intervalo da chave até o INSERT.
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		_, err = tx.ExecContext(ctx, `UPDATE sessions WITH (UPDLOCK, HOLDLOCK)
SET data = @p2, expires = @p3, modified = @p4 WHERE id = @p1;
IF @@ROWCOUNT = 0
    INSERT INTO sessions (id, data, expires, created, modified) VALUES (@p1, @p2, @p3, @p4, @p4);`, key, data, expires.Unix(), now)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	statement := `INSERT INTO sessions (id, data, expires, created, modified) VALUES (?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET data = excluded.data, expires = excluded.expires, modified = excluded.modified`
	args := []any{key, data, expires.Unix(), now, now}
	if s.dialect == migrate.MySQL {
		statement = `INSERT INTO sessions (id, data, expires, created, modified) VALUES (?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE data = ?, expires = ?, modified = ?`
		args = append(args, data, expires.Unix(), now)
	}
	_, err = s.db.ExecContext(ctx, statement, args...)
	return err
}

func (s *SQLSessionStore[T]) Get(ctx context.Context, key string) (T, bool, error) {
	var value T
	var data []byte
	statement := "SELECT data FROM sessions WHERE id = ? AND expires > ?"
	if s.dialect == migrate.SQLServer {
		statement = "SELECT data FROM sessions WHERE id = @p1 AND expires > @p2"
	}
	err := s.db.QueryRowContext(ctx, statement, key, time.Now().Unix()).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return value, false, nil
	}
	if err != nil {
		return value, false, err
	}
	if err := json.Unmarshal(data, &value); err != nil {
		var zero T
		return zero, false, fmt.Errorf("web: decodificar sessão: %w", err)
	}
	return value, true, nil
}

func (s *SQLSessionStore[T]) Delete(ctx context.Context, key string) error {
	statement := "DELETE FROM sessions WHERE id = ?"
	if s.dialect == migrate.SQLServer {
		statement = "DELETE FROM sessions WHERE id = @p1"
	}
	_, err := s.db.ExecContext(ctx, statement, key)
	return err
}

func (s *SQLSessionStore[T]) Move(ctx context.Context, from, to string) (bool, error) {
	statement := "UPDATE sessions SET id = ? WHERE id = ? AND expires > ?"
	if s.dialect == migrate.SQLServer {
		statement = "UPDATE sessions SET id = @p1 WHERE id = @p2 AND expires > @p3"
	}
	result, err := s.db.ExecContext(ctx, statement, to, from, time.Now().Unix())
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

// Purge remove registros vencidos até o instante informado.
func (s *SQLSessionStore[T]) Purge(ctx context.Context, now time.Time) (int64, error) {
	statement := "DELETE FROM sessions WHERE expires <= ?"
	if s.dialect == migrate.SQLServer {
		statement = "DELETE FROM sessions WHERE expires <= @p1"
	}
	result, err := s.db.ExecContext(ctx, statement, now.Unix())
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
