// Package migrate aplica e reverte versões do esquema de uma aplicação.
package migrate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strconv"
	"time"
)

type Dialect string

const (
	SQLite    Dialect = "sqlite"
	SQLServer Dialect = "sqlserver"
	MySQL     Dialect = "mysql"
)

// Migration declara os comandos de uma versão na ordem em que serão executados.
// Cada item é um comando passado diretamente ao driver, sem separadores de CLI como GO.
type Migration struct {
	Version int64
	Name    string
	Up      []string
	Down    []string
}

type Version struct {
	Number  int64
	Name    string
	Applied bool
	Dirty   bool
}

// Runner usa a conexão da aplicação. Defina Migrations na ordem crescente de versão.
type Runner struct {
	DB         *sql.DB
	Dialect    Dialect
	Migrations []Migration
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

const ledger = "vereda_schema_versions"

// Status lista as versões, inclusive uma versão MySQL interrompida.
func (r Runner) Status(ctx context.Context) ([]Version, error) {
	var versions []Version
	err := r.run(ctx, func(db executor) error {
		var err error
		versions, err = r.status(ctx, db)
		return err
	})
	return versions, err
}

// Apply executa as versões pendentes em ordem e registra as aplicadas.
func (r Runner) Apply(ctx context.Context) error {
	return r.change(ctx, false)
}

// Rollback reverte a última versão aplicada.
func (r Runner) Rollback(ctx context.Context) error {
	return r.change(ctx, true)
}

// Resolve encerra uma versão interrompida no MySQL depois que o esquema foi
// conferido, como o "migrations mark_migrated" do CakePHP: applied registra a
// versão como aplicada; false a retira do histórico. Só a versão marcada como
// interrompida pode ser resolvida.
func (r Runner) Resolve(ctx context.Context, version int64, applied bool) error {
	return r.run(ctx, func(db executor) error {
		state, err := r.status(ctx, db)
		if err != nil {
			return err
		}
		for _, v := range state {
			if v.Number != version {
				continue
			}
			if !v.Dirty {
				return fmt.Errorf("migrate: a versão %d não está interrompida", version)
			}
			where := " WHERE version_id = " + strconv.FormatInt(version, 10)
			statement := "DELETE FROM " + ledger + where
			if applied {
				statement = "UPDATE " + ledger + " SET dirty = 0" + where
			}
			_, err := db.ExecContext(ctx, statement)
			return err
		}
		return fmt.Errorf("migrate: versão %d não declarada", version)
	})
}

func (r Runner) change(ctx context.Context, reverse bool) error {
	return r.run(ctx, func(db executor) error {
		state, err := r.status(ctx, db)
		if err != nil {
			return err
		}
		last := -1
		for i, version := range state {
			if version.Dirty {
				return fmt.Errorf("migrate: versão %d interrompida no MySQL, verifique o esquema e o histórico", version.Number)
			}
			if version.Applied {
				last = i
			}
		}
		if reverse {
			if last < 0 {
				return nil
			}
			return r.write(ctx, db, r.Migrations[last], true)
		}
		for _, m := range r.Migrations[last+1:] {
			if err := r.write(ctx, db, m, false); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Runner) write(ctx context.Context, db executor, m Migration, reverse bool) error {
	version := strconv.FormatInt(m.Version, 10)
	where := " WHERE version_id = " + version
	statements := m.Up
	mark := "INSERT INTO " + ledger + " (version_id, dirty) VALUES (" + version + ", 1)"
	finish := "UPDATE " + ledger + " SET dirty = 0" + where
	if reverse {
		statements = m.Down
		mark = "UPDATE " + ledger + " SET dirty = 1" + where
		finish = "DELETE FROM " + ledger + where
	}
	commands := append([]string{mark}, statements...)
	commands = append(commands, finish)
	for i, statement := range commands {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate: versão %d (%s), passo %d: %w", m.Version, m.Name, i+1, err)
		}
	}
	return nil
}

func (r Runner) status(ctx context.Context, db executor) ([]Version, error) {
	rows, err := db.QueryContext(ctx, "SELECT version_id, dirty FROM "+ledger+" ORDER BY version_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := make([]Version, 0, len(r.Migrations))
	for _, m := range r.Migrations {
		versions = append(versions, Version{Number: m.Version, Name: m.Name})
	}
	index := 0
	for rows.Next() {
		var number int64
		var dirty int
		if err := rows.Scan(&number, &dirty); err != nil {
			return nil, err
		}
		if index == len(versions) || versions[index].Number != number {
			return nil, fmt.Errorf("migrate: histórico não corresponde à sequência declarada na versão %d", number)
		}
		versions[index].Applied = dirty == 0
		versions[index].Dirty = dirty != 0
		index++
	}
	return versions, rows.Err()
}

func (r Runner) run(ctx context.Context, work func(executor) error) error {
	if r.DB == nil {
		return errors.New("migrate: conexão ausente")
	}
	var previous int64
	for _, m := range r.Migrations {
		if m.Version <= previous || m.Name == "" || len(m.Up) == 0 || len(m.Down) == 0 {
			return fmt.Errorf("migrate: declaração inválida para versão %d", m.Version)
		}
		previous = m.Version
	}
	schema := "CREATE TABLE " + ledger + " (version_id BIGINT NOT NULL PRIMARY KEY, dirty INTEGER NOT NULL)"
	switch r.Dialect {
	case MySQL:
		return r.mysql(ctx, func(conn *sql.Conn) error {
			if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+schema[len("CREATE TABLE "):]); err != nil {
				return err
			}
			return work(conn)
		})
	case SQLite, SQLServer:
	default:
		return fmt.Errorf("migrate: dialeto desconhecido %q", r.Dialect)
	}

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if r.Dialect == SQLServer {
		var result int
		err := tx.QueryRowContext(ctx, "DECLARE @status int; EXEC @status = sp_getapplock @Resource='vereda_schema_versions', @LockMode='Exclusive', @LockOwner='Transaction', @LockTimeout=10000; SELECT @status").Scan(&result)
		if err != nil {
			return err
		}
		if result < 0 {
			return fmt.Errorf("migrate: bloqueio SQL Server indisponível (%d)", result)
		}
		schema = "IF OBJECT_ID('" + ledger + "', 'U') IS NULL " + schema
	} else {
		schema = "CREATE TABLE IF NOT EXISTS " + schema[len("CREATE TABLE "):]
	}
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return err
	}
	if r.Dialect == SQLite {
		if _, err := tx.ExecContext(ctx, "UPDATE "+ledger+" SET dirty = dirty WHERE 1 = 0"); err != nil {
			return err
		}
	}
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// O MySQL confirma DDL implicitamente. O histórico marca a versão antes de
// qualquer mudança e exige intervenção se o processo for interrompido.
func (r Runner) mysql(ctx context.Context, work func(*sql.Conn) error) error {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	const key = "CONCAT('vereda:', SHA2(DATABASE(), 224))"
	var locked sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK("+key+", 10)").Scan(&locked); err != nil {
		return err
	}
	if locked.Int64 != 1 || !locked.Valid {
		return errors.New("migrate: bloqueio MySQL indisponível")
	}
	defer func() {
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		var released sql.NullInt64
		if err := conn.QueryRowContext(release, "SELECT RELEASE_LOCK("+key+")").Scan(&released); err != nil || released.Int64 != 1 {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()
	return work(conn)
}
