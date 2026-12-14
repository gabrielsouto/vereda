package schema

import (
	"context"
	"database/sql"
	"fmt"
)

func inspectPostgreSQL(ctx context.Context, db Queryer, t *Table) error {
	args := []any{t.Name}
	err := each(ctx, db, `SELECT column_name, data_type, character_maximum_length, numeric_precision, numeric_scale, datetime_precision,
	is_nullable = 'YES', (is_identity = 'YES' OR COALESCE(column_default LIKE 'nextval(%', false))
FROM information_schema.columns
WHERE table_schema = current_schema() AND table_name = $1
ORDER BY ordinal_position`, args, func(rows *sql.Rows) error {
		var c Column
		var kind string
		var length, precision, scale, timePrecision sql.NullInt64
		if err := rows.Scan(&c.Name, &kind, &length, &precision, &scale, &timePrecision, &c.Null, &c.Identity); err != nil {
			return err
		}
		switch kind {
		case "integer", "smallint":
			c.Type = Integer
		case "bigint":
			c.Type = BigInteger
		case "character", "character varying":
			c.Type, c.Length = String, int(length.Int64)
			if !length.Valid {
				c.Type = Text
			}
		case "text":
			c.Type = Text
		case "bytea":
			c.Type = Blob
		case "boolean":
			c.Type = Boolean
		case "numeric":
			c.Type, c.Precision, c.Scale = Decimal, int(precision.Int64), int(scale.Int64)
		case "date":
			c.Type = Date
		case "timestamp without time zone":
			c.Type = DateTime
		case "timestamp with time zone":
			c.Type = DateTimeTZ
		case "uuid":
			c.Type = UUID
		case "json":
			c.Type = JSON
		case "jsonb":
			c.Type = JSONB
		default:
			return fmt.Errorf("schema: tipo PostgreSQL %q em %s", kind, c.Name)
		}
		if (c.Type==DateTime||c.Type==DateTimeTZ)&&timePrecision.Valid {
			c.TimePrecision=catalogTemporalPrecision("postgres",c.Type,int(timePrecision.Int64))
		}
		t.Columns = append(t.Columns, c)
		return nil
	})
	if err != nil || len(t.Columns) == 0 {
		return err
	}

	indexes := make(map[string]int)
	err = each(ctx, db, `SELECT idx.relname, a.attname, i.indisprimary, i.indisunique
FROM pg_index i
JOIN pg_class rel ON rel.oid = i.indrelid
JOIN pg_namespace ns ON ns.oid = rel.relnamespace
JOIN pg_class idx ON idx.oid = i.indexrelid
CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, position)
JOIN pg_attribute a ON a.attrelid = rel.oid AND a.attnum = k.attnum
WHERE ns.nspname = current_schema() AND rel.relname = $1
  AND i.indisvalid AND i.indpred IS NULL AND i.indexprs IS NULL AND k.position <= i.indnkeyatts
ORDER BY idx.relname, k.position`, args, func(rows *sql.Rows) error {
		var index, column string
		var primary, unique bool
		if err := rows.Scan(&index, &column, &primary, &unique); err != nil {
			return err
		}
		if primary {
			t.PrimaryKey = append(t.PrimaryKey, column)
			return nil
		}
		pos, exists := indexes[index]
		if !exists {
			pos = len(t.Indexes)
			indexes[index] = pos
			t.Indexes = append(t.Indexes, Index{Name: index, Unique: unique})
		}
		t.Indexes[pos].Columns = append(t.Indexes[pos].Columns, column)
		return nil
	})
	if err != nil {
		return err
	}

	keys := make(map[string]int)
	return each(ctx, db, `SELECT fk.conname, source_column.attname,
	target.relname, target_column.attname, fk.confdeltype::text, fk.confupdtype::text
FROM pg_constraint fk
JOIN pg_class source ON source.oid = fk.conrelid
JOIN pg_namespace source_ns ON source_ns.oid = source.relnamespace
JOIN pg_class target ON target.oid = fk.confrelid
JOIN pg_namespace target_ns ON target_ns.oid = target.relnamespace
CROSS JOIN LATERAL unnest(fk.conkey, fk.confkey) WITH ORDINALITY AS k(source_num, target_num, position)
JOIN pg_attribute source_column ON source_column.attrelid = source.oid AND source_column.attnum = k.source_num
JOIN pg_attribute target_column ON target_column.attrelid = target.oid AND target_column.attnum = k.target_num
WHERE fk.contype = 'f' AND source_ns.nspname = current_schema() AND source.relname = $1
  AND target_ns.nspname = current_schema()
ORDER BY fk.conname, k.position`, args, func(rows *sql.Rows) error {
		var name, column, target, referenced, action, update string
		if err := rows.Scan(&name, &column, &target, &referenced, &action, &update); err != nil {
			return err
		}
		pos, exists := keys[name]
		if !exists {
			pos = len(t.ForeignKeys)
			keys[name] = pos
			t.ForeignKeys = append(t.ForeignKeys, ForeignKey{Name: name, References: target, OnDelete: postgresAction(action), OnUpdate: updateAction(postgresAction(update))})
		}
		t.ForeignKeys[pos].Columns = append(t.ForeignKeys[pos].Columns, column)
		t.ForeignKeys[pos].ReferencedColumns = append(t.ForeignKeys[pos].ReferencedColumns, referenced)
		return nil
	})
}

// postgresAction traduz os códigos do catálogo pg_constraint.
func postgresAction(action string) Action {
	switch action {
	case "c":
		return Cascade
	case "n":
		return SetNull
	case "r":
		return Restrict
	case "d":
		return SetDefault
	default:
		return NoAction
	}
}
