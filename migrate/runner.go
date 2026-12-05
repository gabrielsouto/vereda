// Package migrate aplica e reverte versões do esquema de uma aplicação.
package migrate

import (
	"cmp"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
)

type Dialect string

const (
	SQLite     Dialect = "sqlite"
	SQLServer  Dialect = "sqlserver"
	MySQL      Dialect = "mysql"
	PostgreSQL Dialect = "postgres"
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
// Plugin separa o histórico das migrations de um plugin, como o
// {plugin}_phinxlog do CakePHP: "Blog" grava em blog_vereda_schema_versions.
type Runner struct {
	DB         *sql.DB
	Dialect    Dialect
	Migrations []Migration
	Plugin     string
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

const ledger = "vereda_schema_versions"

// Ledger devolve a tabela de histórico deste runner.
func (r Runner) Ledger() string {
	if r.Plugin == "" {
		return ledger
	}
	return pluginPrefix(r.Plugin) + "_" + ledger
}

// pluginPrefix converte o nome do plugin como o Inflector::underscore do Cake,
// mantendo apenas letras, dígitos e sublinhados.
func pluginPrefix(name string) string {
	var out []rune
	for i, c := range name {
		switch {
		case c >= 'A' && c <= 'Z':
			if i > 0 {
				out = append(out, '_')
			}
			out = append(out, c+('a'-'A'))
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_':
			out = append(out, c)
		}
	}
	return string(out)
}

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
	return r.Change(ctx, ChangeOptions{})
}

// Rollback reverte a última versão aplicada.
func (r Runner) Rollback(ctx context.Context) error {
	return r.Change(ctx, ChangeOptions{Reverse: true, Count: 1})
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
			statement := "DELETE FROM " + r.Ledger() + where
			if applied {
				statement = "UPDATE " + r.Ledger() + " SET dirty = 0" + where
			}
			_, err := db.ExecContext(ctx, statement)
			return err
		}
		return fmt.Errorf("migrate: versão %d não declarada", version)
	})
}

// ChangeOptions seleciona migrations por versão ou quantidade. No rollback,
// a versão-alvo permanece aplicada. Target igual a zero omite o limite.
type ChangeOptions struct {
	Reverse bool
	Target  int64
	Count   int
	Fake    bool
}

// MarkOptions seleciona as versões que serão registradas sem executar DDL.
// Sem alvo, todas as versões pendentes são selecionadas.
type MarkOptions struct {
	Target  int64
	Only    bool
	Exclude bool
}

// MarkMigrated registra migrations aplicadas fora do runner.
func (r Runner) MarkMigrated(ctx context.Context, options MarkOptions) error {
	if options.Only && options.Exclude || options.Target == 0 && (options.Only || options.Exclude) {
		return errors.New("migrate: only e exclude são exclusivos e exigem versão-alvo")
	}
	selection := ChangeOptions{Target: options.Target}
	if err := r.validateOptions(selection); err != nil {
		return err
	}
	return r.run(ctx, func(db executor) error {
		state, err := r.status(ctx, db)
		if err != nil {
			return err
		}
		plan, err := r.plan(state, selection)
		if err != nil {
			return err
		}
		for _, m := range plan {
			if options.Only && m.Version != options.Target || options.Exclude && m.Version == options.Target {
				continue
			}
			if err := r.updateHistory(ctx, db, m.Version, false); err != nil {
				return err
			}
		}
		return nil
	})
}

// Change aplica ou reverte o plano e atualiza o histórico sob o mesmo lock.
// Fake atualiza somente o histórico, inclusive em bancos com DDL não transacional.
func (r Runner) Change(ctx context.Context, options ChangeOptions) error {
	if err := r.validateOptions(options); err != nil {
		return err
	}
	return r.run(ctx, func(db executor) error {
		state, err := r.status(ctx, db)
		if err != nil {
			return err
		}
		plan, err := r.plan(state, options)
		if err != nil {
			return err
		}
		for _, m := range plan {
			if options.Fake {
				if err := r.updateHistory(ctx, db, m.Version, options.Reverse); err != nil {
					return err
				}
			} else if err := r.write(ctx, db, m, options.Reverse); err != nil {
				return err
			}
		}
		return nil
	})
}

// Preview lista os comandos SQL que Change executaria. A consulta usa o
// histórico quando ele existe e deixa a base intacta.
func (r Runner) Preview(ctx context.Context, options ChangeOptions) ([]string, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	if err := r.validateOptions(options); err != nil {
		return nil, err
	}
	var existsSQL string
	switch r.Dialect {
	case SQLite:
		existsSQL = "SELECT CASE WHEN EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = '" + r.Ledger() + "') THEN 1 ELSE 0 END"
	case MySQL:
		existsSQL = "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = '" + r.Ledger() + "'"
	case SQLServer:
		existsSQL = "SELECT CASE WHEN OBJECT_ID('" + r.Ledger() + "', 'U') IS NULL THEN 0 ELSE 1 END"
	case PostgreSQL:
		existsSQL = "SELECT CASE WHEN to_regclass('" + r.Ledger() + "') IS NULL THEN 0 ELSE 1 END"
	default:
		return nil, fmt.Errorf("migrate: dialeto desconhecido %q", r.Dialect)
	}
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var exists int
	if err := conn.QueryRowContext(ctx, existsSQL).Scan(&exists); err != nil {
		return nil, err
	}
	state := r.declared()
	if exists > 0 {
		state, err = r.status(ctx, conn)
		if err != nil {
			return nil, err
		}
	}
	plan, err := r.plan(state, options)
	if err != nil {
		return nil, err
	}
	var statements []string
	for _, m := range plan {
		if options.Fake {
			statements = append(statements, r.historySQL(m.Version, options.Reverse))
		} else if options.Reverse {
			statements = append(statements, m.Down...)
		} else {
			statements = append(statements, m.Up...)
		}
	}
	return statements, nil
}

func (r Runner) validateOptions(options ChangeOptions) error {
	if options.Count < 0 || options.Target < 0 || options.Count > 0 && options.Target > 0 {
		return errors.New("migrate: informe uma versão-alvo ou uma quantidade positiva")
	}
	if options.Target > 0 && !slices.ContainsFunc(r.Migrations, func(m Migration) bool { return m.Version == options.Target }) {
		return fmt.Errorf("migrate: versão %d não declarada", options.Target)
	}
	return nil
}

func (r Runner) plan(state []Version, options ChangeOptions) ([]Migration, error) {
	var plan []Migration
	for i, version := range state {
		if version.Dirty {
			return nil, fmt.Errorf("migrate: versão %d interrompida no MySQL, verifique o esquema e o histórico", version.Number)
		}
		if options.Reverse {
			if version.Applied && version.Number > options.Target {
				plan = append(plan, r.Migrations[i])
			}
		} else if !version.Applied && (options.Target == 0 || version.Number <= options.Target) {
			plan = append(plan, r.Migrations[i])
		}
	}
	if options.Reverse {
		slices.Reverse(plan)
	}
	if options.Count > 0 && options.Count < len(plan) {
		plan = plan[:options.Count]
	}
	return plan, nil
}

func (r Runner) updateHistory(ctx context.Context, db executor, number int64, reverse bool) error {
	if _, err := db.ExecContext(ctx, r.historySQL(number, reverse)); err != nil {
		return fmt.Errorf("migrate: histórico da versão %d: %w", number, err)
	}
	return nil
}

func (r Runner) historySQL(number int64, reverse bool) string {
	version := strconv.FormatInt(number, 10)
	if reverse {
		return "DELETE FROM " + r.Ledger() + " WHERE version_id = " + version
	}
	return "INSERT INTO " + r.Ledger() + " (version_id, dirty) VALUES (" + version + ", 0)"
}

func (r Runner) write(ctx context.Context, db executor, m Migration, reverse bool) error {
	version := strconv.FormatInt(m.Version, 10)
	where := " WHERE version_id = " + version
	statements := m.Up
	mark := "INSERT INTO " + r.Ledger() + " (version_id, dirty) VALUES (" + version + ", 1)"
	finish := "UPDATE " + r.Ledger() + " SET dirty = 0" + where
	if reverse {
		statements = m.Down
		mark = "UPDATE " + r.Ledger() + " SET dirty = 1" + where
		finish = "DELETE FROM " + r.Ledger() + where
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
	rows, err := db.QueryContext(ctx, "SELECT version_id, dirty FROM "+r.Ledger()+" ORDER BY version_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := r.declared()
	for rows.Next() {
		var number int64
		var dirty int
		if err := rows.Scan(&number, &dirty); err != nil {
			return nil, err
		}
		index, found := slices.BinarySearchFunc(versions, number, func(v Version, number int64) int {
			return cmp.Compare(v.Number, number)
		})
		if !found {
			return nil, fmt.Errorf("migrate: histórico não corresponde à sequência declarada na versão %d", number)
		}
		versions[index].Applied = dirty == 0
		versions[index].Dirty = dirty != 0
	}
	return versions, rows.Err()
}

func (r Runner) declared() []Version {
	versions := make([]Version, 0, len(r.Migrations))
	for _, m := range r.Migrations {
		versions = append(versions, Version{Number: m.Version, Name: m.Name})
	}
	return versions
}

func (r Runner) validate() error {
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
	return nil
}

func (r Runner) run(ctx context.Context, work func(executor) error) error {
	if err := r.validate(); err != nil {
		return err
	}
	schema := "CREATE TABLE " + r.Ledger() + " (version_id BIGINT NOT NULL PRIMARY KEY, dirty INTEGER NOT NULL)"
	switch r.Dialect {
	case MySQL:
		return r.mysql(ctx, func(conn *sql.Conn) error {
			if _, err := conn.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+schema[len("CREATE TABLE "):]); err != nil {
				return err
			}
			return work(conn)
		})
	case SQLite, SQLServer, PostgreSQL:
	default:
		return fmt.Errorf("migrate: dialeto desconhecido %q", r.Dialect)
	}

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if r.Dialect == PostgreSQL {
		// O lock cobre a criação do histórico e é liberado ao concluir a transação.
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext(current_schema()), hashtext('"+r.Ledger()+"'))"); err != nil {
			return err
		}
	}
	if r.Dialect == SQLServer {
		var result int
		err := tx.QueryRowContext(ctx, "DECLARE @status int; EXEC @status = sp_getapplock @Resource='"+r.Ledger()+"', @LockMode='Exclusive', @LockOwner='Transaction', @LockTimeout=10000; SELECT @status").Scan(&result)
		if err != nil {
			return err
		}
		if result < 0 {
			return fmt.Errorf("migrate: bloqueio SQL Server indisponível (%d)", result)
		}
		schema = "IF OBJECT_ID('" + r.Ledger() + "', 'U') IS NULL " + schema
	} else {
		schema = "CREATE TABLE IF NOT EXISTS " + schema[len("CREATE TABLE "):]
	}
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return err
	}
	if r.Dialect == SQLite {
		if _, err := tx.ExecContext(ctx, "UPDATE "+r.Ledger()+" SET dirty = dirty WHERE 1 = 0"); err != nil {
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
