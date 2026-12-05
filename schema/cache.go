package schema

import (
	"context"
	"database/sql"
	"slices"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/migrate"
)

// Tables lista as tabelas da base em ordem alfabética, como
// listTables() na coleção de esquema do CakePHP. No SQL Server, só as do
// esquema padrão do usuário; no MySQL, só as da base corrente.
func Tables(ctx context.Context, db Queryer, d migrate.Dialect) ([]string, error) {
	var query string
	switch d {
	case migrate.SQLite:
		query = "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'"
	case migrate.SQLServer:
		query = "SELECT TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_TYPE = 'BASE TABLE' AND TABLE_SCHEMA = SCHEMA_NAME()"
	case migrate.MySQL:
		query = "SELECT TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_TYPE = 'BASE TABLE' AND TABLE_SCHEMA = DATABASE()"
	case migrate.PostgreSQL:
		query = "SELECT table_name FROM information_schema.tables WHERE table_type = 'BASE TABLE' AND table_schema = current_schema()"
	default:
		return nil, supported(d)
	}
	var names []string
	err := each(ctx, db, query, nil, func(rows *sql.Rows) error {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		names = append(names, name)
		return nil
	})
	slices.Sort(names)
	return names, err
}

// Cached guarda a introspecção num cache, como o _cake_model_ do CakePHP: a
// primeira leitura de uma tabela consulta o catálogo do banco e as demais
// vêm do cache. Build e Clear correspondem a "schema_cache build" e
// "schema_cache clear".
type Cached struct {
	Cache   *cache.Cache
	DB      Queryer
	Dialect migrate.Dialect
	// Connection prefixa as chaves, como o nome da conexão no Cake.
	Connection string
}

func (c Cached) key(table string) string {
	connection := c.Connection
	if connection == "" {
		connection = "default"
	}
	return connection + "_" + table
}

// Inspect devolve a tabela do cache ou do banco, gravando o resultado.
func (c Cached) Inspect(ctx context.Context, table string) (Table, error) {
	if err := checkName("tabela", table); err != nil {
		return Table{}, err
	}
	return cache.Remember(ctx, c.Cache, c.key(table), func(ctx context.Context) (Table, error) {
		return Inspect(ctx, c.DB, c.Dialect, table)
	})
}

// Build lê de novo as tabelas pedidas, ou todas, e grava no cache.
// Devolve os nomes gravados.
func (c Cached) Build(ctx context.Context, tables ...string) ([]string, error) {
	if len(tables) == 0 {
		var err error
		if tables, err = Tables(ctx, c.DB, c.Dialect); err != nil {
			return nil, err
		}
	}
	var built []string
	for _, name := range tables {
		if err := checkName("tabela", name); err != nil {
			return built, err
		}
		table, err := Inspect(ctx, c.DB, c.Dialect, name)
		if err != nil {
			return built, err
		}
		if err := c.Cache.Write(ctx, c.key(name), table); err != nil {
			return built, err
		}
		built = append(built, name)
	}
	return built, nil
}

// Clear remove as tabelas pedidas do cache, ou todas as da configuração.
func (c Cached) Clear(ctx context.Context, tables ...string) error {
	if len(tables) == 0 {
		return c.Cache.Clear(ctx)
	}
	for _, name := range tables {
		if err := checkName("tabela", name); err != nil {
			return err
		}
		if err := c.Cache.Delete(ctx, c.key(name)); err != nil {
			return err
		}
	}
	return nil
}
