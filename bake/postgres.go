package bake

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

type postgresReader struct {
	db        *sql.DB
	inspected map[string]schema.Table
}

func (r postgresReader) inspect(ctx context.Context, table string) (schema.Table, error) {
	if t, ok := r.inspected[table]; ok {
		return t, nil
	}
	t, err := schema.Inspect(ctx, r.db, migrate.PostgreSQL, table)
	if err == nil {
		r.inspected[table] = t
	}
	return t, err
}

func (r postgresReader) columns(ctx context.Context, table string) ([]Column, error) {
	t, err := r.inspect(ctx, table)
	if err != nil {
		return nil, err
	}
	out := make([]Column, 0, len(t.Columns))
	for _, c := range t.Columns {
		out = append(out, Column{
			Name: c.Name, Kind: kindOf(string(c.Type)), Type: strings.ToLower(string(c.Type)), NotNull: !c.Null, MaxLength: c.Length,
			PrimaryKey: slices.Contains(t.PrimaryKey, c.Name),
			Unique: slices.ContainsFunc(t.Indexes, func(i schema.Index) bool {
				return i.Unique && len(i.Columns) == 1 && i.Columns[0] == c.Name
			}),
		})
	}
	return out, nil
}

func (r postgresReader) foreignKeys(ctx context.Context, table string) ([]keyReference, error) {
	t, err := r.inspect(ctx, table)
	if err != nil {
		return nil, err
	}
	var out []keyReference
	for _, fk := range t.ForeignKeys {
		for _, column := range fk.Columns {
			out = append(out, keyReference{Column: column, Target: fk.References,
				SingleID: len(fk.Columns) == 1 && slices.Equal(fk.ReferencedColumns, []string{"id"})})
		}
	}
	return out, nil
}

func (r postgresReader) references(ctx context.Context, table string) ([]keyReference, error) {
	return readKeys(ctx, r.db, `SELECT a.attname, source.relname, true
FROM pg_constraint fk
JOIN pg_class source ON source.oid = fk.conrelid
JOIN pg_namespace source_ns ON source_ns.oid = source.relnamespace
JOIN pg_class target ON target.oid = fk.confrelid
JOIN pg_namespace target_ns ON target_ns.oid = target.relnamespace
JOIN pg_attribute a ON a.attrelid = source.oid AND a.attnum = fk.conkey[1]
JOIN pg_attribute b ON b.attrelid = target.oid AND b.attnum = fk.confkey[1]
WHERE fk.contype = 'f' AND cardinality(fk.conkey) = 1 AND b.attname = 'id'
  AND target_ns.nspname = current_schema() AND source_ns.nspname = current_schema()
  AND target.relname = $1
ORDER BY source.relname, a.attname`, table)
}

func (r postgresReader) tables(ctx context.Context) ([]string, error) {
	return schema.Tables(ctx, r.db, migrate.PostgreSQL)
}
