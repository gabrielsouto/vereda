package schema

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gabrielsouto/vereda/migrate"
)

// ErrTableNotFound indica que a tabela não existe no banco.
var ErrTableNotFound = errors.New("schema: tabela não encontrada")

// Queryer é satisfeito por *sql.DB, *sql.Conn e *sql.Tx.
type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Inspect lê a definição de uma tabela no catálogo do banco e a devolve no
// mesmo formato usado para declará-la, como o TableSchema do CakePHP. Índices
// e chaves estrangeiras vêm ordenados por nome; a chave primária fica fora dos
// índices. No SQLite, o nome das chaves estrangeiras vem do CREATE TABLE.
func Inspect(ctx context.Context, db Queryer, d migrate.Dialect, table string) (Table, error) {
	if err := checkName("tabela", table); err != nil {
		return Table{}, err
	}
	t := Table{Name: table, PrimaryKey: []string{}, Indexes: []Index{}, ForeignKeys: []ForeignKey{}}
	var err error
	switch d {
	case migrate.SQLite:
		err = inspectSQLite(ctx, db, &t)
	case migrate.SQLServer:
		err = inspectSQLServer(ctx, db, &t)
	case migrate.MySQL:
		err = inspectMySQL(ctx, db, &t)
	case migrate.PostgreSQL:
		err = inspectPostgreSQL(ctx, db, &t)
	default:
		err = supported(d)
	}
	if err != nil {
		return Table{}, err
	}
	if len(t.Columns) == 0 {
		return Table{}, fmt.Errorf("%w: %s", ErrTableNotFound, table)
	}
	slices.SortFunc(t.Indexes, func(a, b Index) int { return strings.Compare(a.Name, b.Name) })
	slices.SortFunc(t.ForeignKeys, func(a, b ForeignKey) int { return strings.Compare(a.Name, b.Name) })
	return t, nil
}

func each(ctx context.Context, db Queryer, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

var declared = regexp.MustCompile(`^([A-Z ]+?)\s*(?:\((\d+)(?:\s*,\s*(\d+))?\))?$`)

// sqliteColumn traduz o tipo declarado no CREATE TABLE do SQLite.
func sqliteColumn(name, declaredType string) (Column, error) {
	m := declared.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(declaredType)))
	if m == nil {
		return Column{}, fmt.Errorf("schema: tipo SQLite %q em %s", declaredType, name)
	}
	first, _ := strconv.Atoi(m[2])
	second, _ := strconv.Atoi(m[3])
	c := Column{Name: name}
	switch m[1] {
	case "INTEGER", "INT":
		c.Type = Integer
	case "BIGINT":
		c.Type = BigInteger
	case "VARCHAR", "NVARCHAR", "CHAR":
		c.Type, c.Length = String, first
	case "TEXT", "CLOB":
		c.Type = Text
	case "BLOB":
		c.Type = Blob
	case "BOOLEAN":
		c.Type = Boolean
	case "DECIMAL", "NUMERIC":
		c.Type, c.Precision, c.Scale = Decimal, first, second
	case "DATE":
		c.Type = Date
	case "DATETIME", "TIMESTAMP":
		c.Type = DateTime
	default:
		return Column{}, fmt.Errorf("schema: tipo SQLite %q em %s", declaredType, name)
	}
	return c, nil
}

var sqliteForeignKey = regexp.MustCompile(`(?i)CONSTRAINT\s+["` + "`" + `\[]?(\w+)["` + "`" + `\]]?\s+FOREIGN\s+KEY\s*\(([^)]*)\)`)

func inspectSQLite(ctx context.Context, db Queryer, t *Table) error {
	type key struct {
		position int
		name     string
	}
	var keys []key
	var integerKey string
	err := each(ctx, db, `SELECT name, type, "notnull", pk FROM pragma_table_info(?)`, []any{t.Name}, func(rows *sql.Rows) error {
		var name, declaredType string
		var notNull, pk int
		if err := rows.Scan(&name, &declaredType, &notNull, &pk); err != nil {
			return err
		}
		c, err := sqliteColumn(name, declaredType)
		if err != nil {
			return err
		}
		c.Null = notNull == 0
		if pk > 0 {
			keys = append(keys, key{pk, name})
			if strings.EqualFold(strings.TrimSpace(declaredType), "INTEGER") {
				integerKey = name
			}
		}
		t.Columns = append(t.Columns, c)
		return nil
	})
	if err != nil {
		return err
	}
	slices.SortFunc(keys, func(a, b key) int { return a.position - b.position })
	for _, k := range keys {
		t.PrimaryKey = append(t.PrimaryKey, k.name)
	}
	type indexRow struct {
		name   string
		unique bool
	}
	var indexes []indexRow
	separatePrimaryIndex := false
	err = each(ctx, db, `SELECT name, "unique", origin FROM pragma_index_list(?)`, []any{t.Name}, func(rows *sql.Rows) error {
		var name, origin string
		var unique int
		if err := rows.Scan(&name, &unique, &origin); err != nil {
			return err
		}
		if origin == "pk" {
			separatePrimaryIndex = true
		} else {
			indexes = append(indexes, indexRow{name, unique == 1})
		}
		return nil
	})
	if err != nil {
		return err
	}
	// A single, exactly INTEGER primary key aliases rowid only if
	// SQLite did not create a separate primary-key index.
	if len(keys) == 1 && integerKey != "" && !separatePrimaryIndex {
		for n := range t.Columns {
			if t.Columns[n].Name == integerKey {
				t.Columns[n].Identity = true
				t.Columns[n].Null = false
			}
		}
	}
	for _, ix := range indexes {
		index := Index{Name: ix.name, Unique: ix.unique}
		err := each(ctx, db, `SELECT name FROM pragma_index_info(?) ORDER BY seqno`, []any{ix.name}, func(rows *sql.Rows) error {
			var column string
			if err := rows.Scan(&column); err != nil {
				return err
			}
			index.Columns = append(index.Columns, column)
			return nil
		})
		if err != nil {
			return err
		}
		t.Indexes = append(t.Indexes, index)
	}
	var create string
	err = each(ctx, db, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, []any{t.Name}, func(rows *sql.Rows) error {
		return rows.Scan(&create)
	})
	if err != nil {
		return err
	}
	names := make(map[string]string)
	for _, m := range sqliteForeignKey.FindAllStringSubmatch(create, -1) {
		names[normalizeList(m[2])] = m[1]
	}
	byID := make(map[int]*ForeignKey)
	var order []int
	err = each(ctx, db, `SELECT id, "table", "from", "to", on_delete, on_update FROM pragma_foreign_key_list(?) ORDER BY id, seq`, []any{t.Name}, func(rows *sql.Rows) error {
		var id int
		var target, from, to, onDelete, onUpdate string
		if err := rows.Scan(&id, &target, &from, &to, &onDelete, &onUpdate); err != nil {
			return err
		}
		fk, ok := byID[id]
		if !ok {
			fk = &ForeignKey{References: target, OnDelete: Action(onDelete), OnUpdate: updateAction(Action(onUpdate))}
			byID[id] = fk
			order = append(order, id)
		}
		fk.Columns = append(fk.Columns, from)
		fk.ReferencedColumns = append(fk.ReferencedColumns, to)
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range order {
		fk := byID[id]
		fk.Name = names[strings.Join(fk.Columns, ",")]
		t.ForeignKeys = append(t.ForeignKeys, *fk)
	}
	return nil
}

func normalizeList(list string) string {
	parts := strings.Split(list, ",")
	for i, p := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(p), "\"`[]")
	}
	return strings.Join(parts, ",")
}

func inspectSQLServer(ctx context.Context, db Queryer, t *Table) error {
	object := []any{"dbo." + t.Name}
	err := each(ctx, db, `SELECT c.name, ty.name, c.max_length, c.precision, c.scale, c.is_nullable, c.is_identity
FROM sys.columns c JOIN sys.types ty ON ty.user_type_id = c.user_type_id
WHERE c.object_id = OBJECT_ID(@p1, 'U') ORDER BY c.column_id`, object, func(rows *sql.Rows) error {
		var name, typeName string
		var maxLength, precision, scale int
		var nullable, identity bool
		if err := rows.Scan(&name, &typeName, &maxLength, &precision, &scale, &nullable, &identity); err != nil {
			return err
		}
		c := Column{Name: name, Null: nullable, Identity: identity}
		switch typeName {
		case "int":
			c.Type = Integer
		case "bigint":
			c.Type = BigInteger
		case "nvarchar", "nchar", "varchar", "char":
			c.Type = String
			c.Length = maxLength
			if strings.HasPrefix(typeName, "n") {
				c.Length /= 2
			}
			if maxLength == -1 {
				c.Type, c.Length = Text, 0
			}
		case "ntext", "text":
			c.Type = Text
		case "varbinary":
			if maxLength != -1 {
				return fmt.Errorf("schema: tipo SQL Server %s(%d) em %s", typeName, maxLength, name)
			}
			c.Type = Blob
		case "bit":
			c.Type = Boolean
		case "decimal", "numeric":
			c.Type, c.Precision, c.Scale = Decimal, precision, scale
		case "date":
			c.Type = Date
		case "datetime2":
			c.Type = DateTime
			c.TimePrecision=catalogTemporalPrecision(migrate.SQLServer,c.Type,scale)
		case "datetime", "smalldatetime":
			// Legacy SQL Server datetime has different rounding semantics.
			c.Type = DateTime
		case "datetimeoffset":
			c.Type = DateTimeTZ
			c.TimePrecision=catalogTemporalPrecision(migrate.SQLServer,c.Type,scale)
		case "uniqueidentifier":
			c.Type = UUID
		default:
			return fmt.Errorf("schema: tipo SQL Server %q em %s", typeName, name)
		}
		t.Columns = append(t.Columns, c)
		return nil
	})
	if err != nil {
		return err
	}
	indexes := make(map[string]*Index)
	var order []string
	err = each(ctx, db, `SELECT i.name, i.is_unique, i.is_primary_key, c.name
FROM sys.indexes i
JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id
JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
WHERE i.object_id = OBJECT_ID(@p1, 'U') AND ic.is_included_column = 0
ORDER BY i.name, ic.key_ordinal`, object, func(rows *sql.Rows) error {
		var name, column string
		var unique, primary bool
		if err := rows.Scan(&name, &unique, &primary, &column); err != nil {
			return err
		}
		if primary {
			t.PrimaryKey = append(t.PrimaryKey, column)
			return nil
		}
		if indexes[name] == nil {
			indexes[name] = &Index{Name: name, Unique: unique}
			order = append(order, name)
		}
		indexes[name].Columns = append(indexes[name].Columns, column)
		return nil
	})
	if err != nil {
		return err
	}
	for _, name := range order {
		t.Indexes = append(t.Indexes, *indexes[name])
	}
	keys := make(map[string]*ForeignKey)
	order = nil
	err = each(ctx, db, `SELECT fk.name, pc.name, rt.name, rc.name, fk.delete_referential_action_desc, fk.update_referential_action_desc
FROM sys.foreign_keys fk
JOIN sys.foreign_key_columns fkc ON fkc.constraint_object_id = fk.object_id
JOIN sys.columns pc ON pc.object_id = fkc.parent_object_id AND pc.column_id = fkc.parent_column_id
JOIN sys.tables rt ON rt.object_id = fkc.referenced_object_id
JOIN sys.columns rc ON rc.object_id = fkc.referenced_object_id AND rc.column_id = fkc.referenced_column_id
WHERE fk.parent_object_id = OBJECT_ID(@p1, 'U')
ORDER BY fk.name, fkc.constraint_column_id`, object, func(rows *sql.Rows) error {
		var name, column, target, referenced, action, update string
		if err := rows.Scan(&name, &column, &target, &referenced, &action, &update); err != nil {
			return err
		}
		if keys[name] == nil {
			keys[name] = &ForeignKey{Name: name, References: target, OnDelete: Action(strings.ReplaceAll(action, "_", " ")), OnUpdate: updateAction(Action(strings.ReplaceAll(update, "_", " ")))}
			order = append(order, name)
		}
		keys[name].Columns = append(keys[name].Columns, column)
		keys[name].ReferencedColumns = append(keys[name].ReferencedColumns, referenced)
		return nil
	})
	if err != nil {
		return err
	}
	for _, name := range order {
		t.ForeignKeys = append(t.ForeignKeys, *keys[name])
	}
	return nil
}

func inspectMySQL(ctx context.Context, db Queryer, t *Table) error {
	name := []any{t.Name}
	err := each(ctx, db, `SELECT COLUMN_NAME, DATA_TYPE, COLUMN_TYPE, CHARACTER_MAXIMUM_LENGTH, NUMERIC_PRECISION, NUMERIC_SCALE, DATETIME_PRECISION, IS_NULLABLE, EXTRA
FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, name, func(rows *sql.Rows) error {
		var column, dataType, columnType, nullable, extra string
		var length, precision, scale, timePrecision sql.NullInt64
		if err := rows.Scan(&column, &dataType, &columnType, &length, &precision, &scale, &timePrecision, &nullable, &extra); err != nil {
			return err
		}
		c := Column{Name: column, Null: nullable == "YES", Identity: strings.Contains(extra, "auto_increment")}
		switch strings.ToLower(dataType) {
		case "int":
			c.Type = Integer
		case "bigint":
			c.Type = BigInteger
		case "varchar", "char":
			c.Type, c.Length = String, int(length.Int64)
		case "text", "mediumtext", "longtext":
			c.Type = Text
		case "blob":
			c.Type = Blob
		case "tinyint":
			if !strings.HasPrefix(strings.ToLower(columnType), "tinyint(1)") {
				return fmt.Errorf("schema: tinyint sem largura 1 em %s", column)
			}
			c.Type = Boolean
		case "decimal":
			c.Type, c.Precision, c.Scale = Decimal, int(precision.Int64), int(scale.Int64)
		case "date":
			c.Type = Date
		case "datetime", "timestamp":
			c.Type = DateTime
			if timePrecision.Valid {c.TimePrecision=catalogTemporalPrecision(migrate.MySQL,c.Type,int(timePrecision.Int64))}
		case "json":
			c.Type = JSON
		default:
			return fmt.Errorf("schema: tipo MySQL %q em %s", dataType, column)
		}
		t.Columns = append(t.Columns, c)
		return nil
	})
	if err != nil {
		return err
	}
	indexes := make(map[string]*Index)
	var order []string
	err = each(ctx, db, `SELECT INDEX_NAME, NON_UNIQUE, COLUMN_NAME FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? ORDER BY INDEX_NAME, SEQ_IN_INDEX`, name, func(rows *sql.Rows) error {
		var index, column string
		var nonUnique int
		if err := rows.Scan(&index, &nonUnique, &column); err != nil {
			return err
		}
		if index == "PRIMARY" {
			t.PrimaryKey = append(t.PrimaryKey, column)
			return nil
		}
		if indexes[index] == nil {
			indexes[index] = &Index{Name: index, Unique: nonUnique == 0}
			order = append(order, index)
		}
		indexes[index].Columns = append(indexes[index].Columns, column)
		return nil
	})
	if err != nil {
		return err
	}
	for _, index := range order {
		t.Indexes = append(t.Indexes, *indexes[index])
	}
	keys := make(map[string]*ForeignKey)
	order = nil
	err = each(ctx, db, `SELECT k.CONSTRAINT_NAME, k.COLUMN_NAME, k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME, r.DELETE_RULE, r.UPDATE_RULE
FROM information_schema.KEY_COLUMN_USAGE k
JOIN information_schema.REFERENTIAL_CONSTRAINTS r
  ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME AND r.TABLE_NAME = k.TABLE_NAME
WHERE k.TABLE_SCHEMA = DATABASE() AND k.TABLE_NAME = ? AND k.REFERENCED_TABLE_NAME IS NOT NULL
ORDER BY k.CONSTRAINT_NAME, k.ORDINAL_POSITION`, name, func(rows *sql.Rows) error {
		var key, column, target, referenced, rule, update string
		if err := rows.Scan(&key, &column, &target, &referenced, &rule, &update); err != nil {
			return err
		}
		if keys[key] == nil {
			// RESTRICT e NO ACTION são equivalentes no InnoDB.
			if rule == "RESTRICT" {
				rule = string(NoAction)
			}
			if update == "RESTRICT" {
				update = string(NoAction)
			}
			keys[key] = &ForeignKey{Name: key, References: target, OnDelete: Action(rule), OnUpdate: updateAction(Action(update))}
			order = append(order, key)
		}
		keys[key].Columns = append(keys[key].Columns, column)
		keys[key].ReferencedColumns = append(keys[key].ReferencedColumns, referenced)
		return nil
	})
	if err != nil {
		return err
	}
	for _, key := range order {
		t.ForeignKeys = append(t.ForeignKeys, *keys[key])
	}
	return nil
}
