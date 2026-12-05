package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Tables lista as tabelas da base da conexão, como o listTables() usado pelo
// "migrations reset" do CakePHP. Views e tabelas internas do banco ficam de fora.
func (r Runner) Tables(ctx context.Context) ([]string, error) {
	var query string
	switch r.Dialect {
	case SQLite:
		query = "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
	case MySQL:
		query = "SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name"
	case SQLServer:
		query = "SELECT name FROM sys.tables WHERE is_ms_shipped = 0 AND schema_id = SCHEMA_ID() ORDER BY name"
	case PostgreSQL:
		query = "SELECT tablename FROM pg_tables WHERE schemaname = current_schema() ORDER BY tablename"
	default:
		return nil, fmt.Errorf("migrate: dialeto desconhecido %q", r.Dialect)
	}
	if r.DB == nil {
		return nil, fmt.Errorf("migrate: conexão ausente")
	}
	rows, err := r.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}

// Reset remove todas as tabelas da conexão, com as chaves estrangeiras
// desligadas, e reaplica todas as migrations, como "migrations reset". Com
// dryRun, apenas devolve as tabelas que seriam removidas. A operação apaga
// todos os dados: o comando de console deve pedir confirmação antes.
func (r Runner) Reset(ctx context.Context, dryRun bool) ([]string, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	tables, err := r.Tables(ctx)
	if err != nil || dryRun {
		return tables, err
	}
	if err := r.dropTables(ctx, tables); err != nil {
		return tables, err
	}
	return tables, r.Apply(ctx)
}

func (r Runner) dropTables(ctx context.Context, tables []string) error {
	if len(tables) == 0 {
		return nil
	}
	// Uma conexão dedicada mantém a configuração de chaves estrangeiras da sessão.
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var before, after []string
	switch r.Dialect {
	case SQLite:
		before, after = []string{"PRAGMA foreign_keys = OFF"}, []string{"PRAGMA foreign_keys = ON"}
	case MySQL:
		before, after = []string{"SET FOREIGN_KEY_CHECKS = 0"}, []string{"SET FOREIGN_KEY_CHECKS = 1"}
	case SQLServer:
		// O SQL Server não desliga a verificação para DROP: remove as constraints antes.
		drops, err := sqlServerForeignKeys(ctx, conn)
		if err != nil {
			return err
		}
		before = drops
	}
	for _, statement := range before {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate: reset: %w", err)
		}
	}
	var failure error
	for _, table := range tables {
		statement := "DROP TABLE " + r.quote(table)
		if r.Dialect == PostgreSQL {
			statement += " CASCADE"
		}
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			failure = fmt.Errorf("migrate: reset: tabela %s: %w", table, err)
			break
		}
	}
	for _, statement := range after {
		if _, err := conn.ExecContext(ctx, statement); err != nil && failure == nil {
			failure = fmt.Errorf("migrate: reset: %w", err)
		}
	}
	return failure
}

func sqlServerForeignKeys(ctx context.Context, conn *sql.Conn) ([]string, error) {
	rows, err := conn.QueryContext(ctx, `SELECT QUOTENAME(OBJECT_SCHEMA_NAME(parent_object_id)) + '.' + QUOTENAME(OBJECT_NAME(parent_object_id)), QUOTENAME(name)
		FROM sys.foreign_keys WHERE schema_id = SCHEMA_ID()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var statements []string
	for rows.Next() {
		var table, name string
		if err := rows.Scan(&table, &name); err != nil {
			return nil, err
		}
		statements = append(statements, "ALTER TABLE "+table+" DROP CONSTRAINT "+name)
	}
	return statements, rows.Err()
}

func (r Runner) quote(name string) string {
	switch r.Dialect {
	case MySQL:
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	case SQLServer:
		return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
