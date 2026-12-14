// Package bake gera o código de uma tabela, como o "bin/cake bake all" do CakePHP:
// entidade, Table com validação e regras, controller com CRUD, templates e testes.
//
// O pacote só lê o esquema por database/sql; o comando que abre a conexão
// (e importa o driver) fica na aplicação, como o bin/cake fica no app do Cake.
package bake

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gabrielsouto/vereda/schema"
)

// Column descreve uma coluna lida do banco.
type Column struct {
	Name       string // title
	Kind       string // "int", "string" ou "bool"
	Type       string // tipo SQL em minúsculas, como varchar(40) ou datetime
	NotNull    bool
	MaxLength  int // 0 quando o tipo não tem tamanho
	PrimaryKey bool
	Unique     bool
}

// BelongsTo é uma chave estrangeira desta tabela: articles.user_id → users.id.
type BelongsTo struct {
	Column string // user_id
	Target string // users
}

// BelongsToMany é uma ligação por tabela de junção, encontrada pela convenção
// de nome do Cake: articles e tags se ligam por articles_tags.
type BelongsToMany struct {
	Target           string // articles
	Through          string // articles_tags
	ForeignKey       string // tag_id
	TargetForeignKey string // article_id
	TargetColumns    []Column
}

// HasRelation é uma chave estrangeira em outra tabela que aponta para o id
// da tabela gerada. A unicidade da chave distingue HasOne de HasMany.
type HasRelation struct {
	Target        string
	ForeignKey    string
	TargetColumns []Column
}

// Table é o esquema de uma tabela e das associações que o gerador usa.
type Table struct {
	Name      string // tags
	Columns   []Column
	BelongsTo []BelongsTo
	// BelongsToColumns contém o esquema dos destinos que podem ser ligados por id.
	BelongsToColumns map[BelongsTo][]Column
	BelongsToMany    []BelongsToMany
	HasOne           []HasRelation
	HasMany          []HasRelation
}

// DisplayField segue o Cake: title, name ou label; sem nenhuma delas, a chave primária.
func (t Table) DisplayField() string {
	for _, candidate := range []string{"title", "name", "label", "titulo", "nome"} {
		for _, c := range t.Columns {
			if c.Name == candidate {
				return c.Name
			}
		}
	}
	return "id"
}

// Introspect lê o esquema da tabela em SQLite, SQL Server, MySQL ou PostgreSQL.
func Introspect(ctx context.Context, db *sql.DB, dialect, table string) (Table, error) {
	if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(table) {
		return Table{}, fmt.Errorf("bake: nome de tabela inválido %q", table)
	}
	var s schemaReader
	switch dialect {
	case "sqlite":
		s = sqliteReader{db}
	case "sqlserver":
		s = sqlserverReader{db}
	case "mysql":
		s = mysqlReader{db}
	case "postgres":
		s = postgresReader{db: db, inspected: make(map[string]schema.Table)}
	default:
		return Table{}, fmt.Errorf("bake: dialeto desconhecido %q", dialect)
	}
	t := Table{Name: table}
	var err error
	if t.Columns, err = s.columns(ctx, table); err != nil {
		return t, err
	}
	if len(t.Columns) == 0 {
		return t, fmt.Errorf("bake: tabela %q não encontrada", table)
	}
	keys, err := s.foreignKeys(ctx, table)
	if err != nil {
		return t, err
	}
	tables, err := s.tables(ctx)
	if err != nil {
		return t, err
	}
	columns := map[string][]Column{table: t.Columns}
	readColumns := func(name string) ([]Column, error) {
		if cols, ok := columns[name]; ok {
			return cols, nil
		}
		cols, err := s.columns(ctx, name)
		columns[name] = cols
		return cols, err
	}
	t.BelongsToColumns = make(map[BelongsTo][]Column)
	for _, key := range keys {
		relation := BelongsTo{Column: key.Column, Target: key.Target}
		if !slices.Contains(t.BelongsTo, relation) {
			t.BelongsTo = append(t.BelongsTo, relation)
		}
		fk := slices.IndexFunc(t.Columns, func(c Column) bool { return c.Name == key.Column })
		if key.SingleID && fk >= 0 && t.Columns[fk].Kind == "int" {
			cols, err := readColumns(key.Target)
			if err != nil {
				return t, err
			}
			if hasID(cols) {
				t.BelongsToColumns[relation] = cols
			}
		}
	}
	if hasID(t.Columns) {
		refs, err := s.references(ctx, table)
		if err != nil {
			return t, err
		}
		for _, ref := range refs {
			cols, err := readColumns(ref.Target)
			if err != nil {
				return t, err
			}
			if !hasID(cols) {
				continue
			}
			fk := slices.IndexFunc(cols, func(c Column) bool { return c.Name == ref.Column })
			if fk == -1 || cols[fk].Kind != "int" {
				continue
			}
			relation := HasRelation{Target: ref.Target, ForeignKey: ref.Column, TargetColumns: cols}
			if cols[fk].Unique || cols[fk].PrimaryKey {
				t.HasOne = append(t.HasOne, relation)
			} else {
				t.HasMany = append(t.HasMany, relation)
			}
		}
	}
	for _, other := range tables {
		if other == table {
			continue
		}
		pair := []string{table, other}
		slices.Sort(pair)
		through := pair[0] + "_" + pair[1]
		if !slices.Contains(tables, through) {
			continue
		}
		cols, err := readColumns(other)
		if err != nil {
			return t, err
		}
		t.BelongsToMany = append(t.BelongsToMany, BelongsToMany{
			Target: other, Through: through,
			ForeignKey: Singular(table) + "_id", TargetForeignKey: Singular(other) + "_id",
			TargetColumns: cols,
		})
	}
	return t, nil
}

func hasID(cols []Column) bool {
	if len(cols) == 0 || cols[0].Name != "id" || !cols[0].PrimaryKey || cols[0].Kind != "int" {
		return false
	}
	return !slices.ContainsFunc(cols[1:], func(c Column) bool { return c.PrimaryKey })
}

type schemaReader interface {
	columns(ctx context.Context, table string) ([]Column, error)
	foreignKeys(ctx context.Context, table string) ([]keyReference, error)
	references(ctx context.Context, table string) ([]keyReference, error)
	tables(ctx context.Context) ([]string, error)
}

type keyReference struct {
	Column, Target string
	SingleID       bool
}

var sizeRe = regexp.MustCompile(`\((\d+)\)`)

func kindOf(sqlType string) string {
	t := strings.ToLower(sqlType)
	switch {
	case strings.Contains(t, "int"):
		return "int"
	case t == "bit" || strings.Contains(t, "bool"):
		return "bool"
	default:
		return "string"
	}
}

type sqliteReader struct{ db *sql.DB }

func (r sqliteReader) columns(ctx context.Context, table string) ([]Column, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT name, type, "notnull", pk FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, err
	}
	var cols []Column
	for rows.Next() {
		var c Column
		var typ string
		var notNull, pk int
		if err := rows.Scan(&c.Name, &typ, &notNull, &pk); err != nil {
			rows.Close()
			return nil, err
		}
		c.Kind, c.Type, c.NotNull, c.PrimaryKey = kindOf(typ), strings.ToLower(typ), notNull == 1, pk > 0
		if m := sizeRe.FindStringSubmatch(typ); m != nil {
			c.MaxLength, _ = strconv.Atoi(m[1])
		}
		cols = append(cols, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Colunas únicas sozinhas num índice UNIQUE.
	idx, err := r.db.QueryContext(ctx, `SELECT il.name FROM pragma_index_list(?) il WHERE il."unique" = 1 AND il.origin <> 'pk' AND il.partial = 0`, table)
	if err != nil {
		return nil, err
	}
	var names []string
	for idx.Next() {
		var n string
		if err := idx.Scan(&n); err != nil {
			idx.Close()
			return nil, err
		}
		names = append(names, n)
	}
	idx.Close()
	if err := idx.Err(); err != nil {
		return nil, err
	}
	for _, n := range names {
		var col sql.NullString
		var count int
		if err := r.db.QueryRowContext(ctx, `SELECT MIN(name), COUNT(*) FROM pragma_index_info(?)`, n).Scan(&col, &count); err != nil {
			return nil, err
		}
		for i := range cols {
			if count == 1 && col.Valid && cols[i].Name == col.String {
				cols[i].Unique = true
			}
		}
	}
	return cols, nil
}

func (r sqliteReader) foreignKeys(ctx context.Context, table string) ([]keyReference, error) {
	return readKeys(ctx, r.db, `
SELECT f."from", f."table", (f."to" IS NULL OR f."to" = 'id' COLLATE NOCASE)
    AND NOT EXISTS (SELECT 1 FROM pragma_foreign_key_list(?) x WHERE x.id = f.id AND x.seq > 0)
FROM pragma_foreign_key_list(?) f ORDER BY f."from", f."table"`, table, table)
}

func (r sqliteReader) references(ctx context.Context, table string) ([]keyReference, error) {
	return readKeys(ctx, r.db, `
SELECT f."from", m.name, 1
FROM sqlite_master m JOIN pragma_foreign_key_list(m.name) f
WHERE m.type = 'table' AND f."table" = ? COLLATE NOCASE
  AND (f."to" IS NULL OR f."to" = 'id' COLLATE NOCASE)
  AND NOT EXISTS (SELECT 1 FROM pragma_foreign_key_list(m.name) x WHERE x.id = f.id AND x.seq > 0)
ORDER BY m.name, f."from"`, table)
}

func (r sqliteReader) tables(ctx context.Context) ([]string, error) {
	return stringList(ctx, r.db, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
}

type sqlserverReader struct{ db *sql.DB }

func (r sqlserverReader) columns(ctx context.Context, table string) ([]Column, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT c.name, t.name, c.is_nullable, c.max_length,
       CASE WHEN EXISTS (SELECT 1 FROM sys.index_columns ic JOIN sys.indexes i
           ON i.object_id = ic.object_id AND i.index_id = ic.index_id
           WHERE i.is_primary_key = 1 AND ic.object_id = c.object_id AND ic.column_id = c.column_id) THEN 1 ELSE 0 END,
       CASE WHEN EXISTS (SELECT 1 FROM sys.indexes i JOIN sys.index_columns ic
           ON i.object_id = ic.object_id AND i.index_id = ic.index_id
           WHERE i.is_unique = 1 AND i.is_primary_key = 0 AND i.has_filter = 0 AND i.is_disabled = 0
             AND ic.object_id = c.object_id AND ic.column_id = c.column_id AND ic.key_ordinal = 1
             AND NOT EXISTS (SELECT 1 FROM sys.index_columns x
                 WHERE x.object_id = i.object_id AND x.index_id = i.index_id AND x.key_ordinal > 1))
            THEN 1 ELSE 0 END
FROM sys.columns c JOIN sys.types t ON t.user_type_id = c.user_type_id
WHERE c.object_id = OBJECT_ID(@p1)
ORDER BY c.column_id`, "dbo."+table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []Column
	for rows.Next() {
		var c Column
		var typ string
		var nullable bool
		var maxBytes, pk, unique int
		if err := rows.Scan(&c.Name, &typ, &nullable, &maxBytes, &pk, &unique); err != nil {
			return nil, err
		}
		c.Kind, c.Type, c.NotNull, c.PrimaryKey, c.Unique = kindOf(typ), strings.ToLower(typ), !nullable, pk == 1, unique == 1
		if maxBytes > 0 {
			switch strings.ToLower(typ) {
			case "char", "varchar":
				c.MaxLength = maxBytes
			case "nchar", "nvarchar":
				c.MaxLength = maxBytes / 2
			}
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (r sqlserverReader) foreignKeys(ctx context.Context, table string) ([]keyReference, error) {
	return readKeys(ctx, r.db, `
SELECT pc.name, rt.name, CASE WHEN rc.name = 'id' AND rt.schema_id = SCHEMA_ID('dbo') AND fk.is_disabled = 0
    AND NOT EXISTS (SELECT 1 FROM sys.foreign_key_columns x
        WHERE x.constraint_object_id = fkc.constraint_object_id AND x.constraint_column_id > 1)
    THEN 1 ELSE 0 END
FROM sys.foreign_key_columns fkc
JOIN sys.foreign_keys fk ON fk.object_id = fkc.constraint_object_id
JOIN sys.tables rt ON rt.object_id = fkc.referenced_object_id
JOIN sys.columns pc ON pc.object_id = fkc.parent_object_id AND pc.column_id = fkc.parent_column_id
JOIN sys.columns rc ON rc.object_id = rt.object_id AND rc.column_id = fkc.referenced_column_id
WHERE fkc.parent_object_id = OBJECT_ID(@p1)
ORDER BY pc.column_id`, "dbo."+table)
}

func (r sqlserverReader) references(ctx context.Context, table string) ([]keyReference, error) {
	return readKeys(ctx, r.db, `
SELECT pc.name, t.name, 1
FROM sys.foreign_key_columns f
JOIN sys.foreign_keys fk ON fk.object_id = f.constraint_object_id
JOIN sys.tables t ON t.object_id = f.parent_object_id
JOIN sys.columns pc ON pc.object_id = t.object_id AND pc.column_id = f.parent_column_id
JOIN sys.columns rc ON rc.object_id = f.referenced_object_id AND rc.column_id = f.referenced_column_id
WHERE f.referenced_object_id = OBJECT_ID(@p1) AND rc.name = 'id'
  AND t.schema_id = SCHEMA_ID('dbo') AND fk.is_disabled = 0
  AND NOT EXISTS (SELECT 1 FROM sys.foreign_key_columns x
                  WHERE x.constraint_object_id = f.constraint_object_id AND x.constraint_column_id > 1)
ORDER BY t.name, pc.name`, "dbo."+table)
}

func (r sqlserverReader) tables(ctx context.Context) ([]string, error) {
	return stringList(ctx, r.db, `SELECT name FROM sys.tables WHERE schema_id = SCHEMA_ID('dbo') ORDER BY name`)
}

func readKeys(ctx context.Context, db *sql.DB, query string, args ...any) ([]keyReference, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []keyReference
	for rows.Next() {
		var b keyReference
		if err := rows.Scan(&b.Column, &b.Target, &b.SingleID); err != nil {
			return nil, err
		}
		if !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	return out, rows.Err()
}

func stringList(ctx context.Context, db *sql.DB, query string) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

type mysqlReader struct{ db *sql.DB }

func (r mysqlReader) columns(ctx context.Context, table string) ([]Column, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT c.COLUMN_NAME, c.DATA_TYPE, c.IS_NULLABLE = 'NO', COALESCE(c.CHARACTER_MAXIMUM_LENGTH, 0), c.COLUMN_KEY = 'PRI',
       EXISTS (SELECT 1 FROM information_schema.STATISTICS s
               WHERE s.TABLE_SCHEMA = c.TABLE_SCHEMA AND s.TABLE_NAME = c.TABLE_NAME AND s.COLUMN_NAME = c.COLUMN_NAME
                 AND s.NON_UNIQUE = 0 AND s.INDEX_NAME <> 'PRIMARY'
                 AND (SELECT COUNT(*) FROM information_schema.STATISTICS x
                      WHERE x.TABLE_SCHEMA = s.TABLE_SCHEMA AND x.TABLE_NAME = s.TABLE_NAME AND x.INDEX_NAME = s.INDEX_NAME) = 1)
FROM information_schema.COLUMNS c
WHERE c.TABLE_SCHEMA = DATABASE() AND c.TABLE_NAME = ?
ORDER BY c.ORDINAL_POSITION`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []Column
	for rows.Next() {
		var c Column
		var typ string
		if err := rows.Scan(&c.Name, &typ, &c.NotNull, &c.MaxLength, &c.PrimaryKey, &c.Unique); err != nil {
			return nil, err
		}
		c.Kind, c.Type = kindOf(typ), strings.ToLower(typ)
		if c.Kind != "string" {
			c.MaxLength = 0
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (r mysqlReader) foreignKeys(ctx context.Context, table string) ([]keyReference, error) {
	return readKeys(ctx, r.db, `
SELECT k.COLUMN_NAME, k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME = 'id'
    AND k.REFERENCED_TABLE_SCHEMA = DATABASE()
    AND NOT EXISTS (SELECT 1 FROM information_schema.KEY_COLUMN_USAGE x
        WHERE x.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA AND x.TABLE_NAME = k.TABLE_NAME
          AND x.CONSTRAINT_NAME = k.CONSTRAINT_NAME AND x.ORDINAL_POSITION > 1)
FROM information_schema.KEY_COLUMN_USAGE k
WHERE k.TABLE_SCHEMA = DATABASE() AND k.TABLE_NAME = ? AND k.REFERENCED_TABLE_NAME IS NOT NULL
ORDER BY k.COLUMN_NAME, k.REFERENCED_TABLE_NAME`, table)
}

func (r mysqlReader) references(ctx context.Context, table string) ([]keyReference, error) {
	return readKeys(ctx, r.db, `
SELECT k.COLUMN_NAME, k.TABLE_NAME, 1
FROM information_schema.KEY_COLUMN_USAGE k
WHERE k.TABLE_SCHEMA = DATABASE() AND k.REFERENCED_TABLE_SCHEMA = DATABASE()
  AND k.REFERENCED_TABLE_NAME = ? AND k.REFERENCED_COLUMN_NAME = 'id'
  AND NOT EXISTS (SELECT 1 FROM information_schema.KEY_COLUMN_USAGE x
                  WHERE x.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA AND x.TABLE_NAME = k.TABLE_NAME
                    AND x.CONSTRAINT_NAME = k.CONSTRAINT_NAME AND x.ORDINAL_POSITION > 1)
ORDER BY k.TABLE_NAME, k.COLUMN_NAME`, table)
}

func (r mysqlReader) tables(ctx context.Context) ([]string, error) {
	return stringList(ctx, r.db, `SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME <> 'vereda_migrations' ORDER BY TABLE_NAME`)
}

// ignoredTables são as que o TableScanner do Cake não oferece ao bake.
var ignoredTables = []string{"i18n", "cake_sessions", "sessions"}

// Tables lista as tabelas que o bake pode gerar, como o TableScanner do
// Cake: ficam de fora as de sessão e i18n e as do próprio framework
// (vereda_*, como os históricos de migrations, seeds, filas e locks, também
// os de plugins), no papel das cake_* e phinxlog do Cake.
func Tables(ctx context.Context, db *sql.DB, dialect string) ([]string, error) {
	var s schemaReader
	switch dialect {
	case "sqlite":
		s = sqliteReader{db}
	case "sqlserver":
		s = sqlserverReader{db}
	case "mysql":
		s = mysqlReader{db}
	case "postgres":
		s = postgresReader{db: db, inspected: make(map[string]schema.Table)}
	default:
		return nil, fmt.Errorf("bake: dialeto desconhecido %q", dialect)
	}
	names, err := s.tables(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(names, func(name string) bool {
		return slices.Contains(ignoredTables, name) || strings.HasPrefix(name, "vereda_") ||
			strings.Contains(name, "_vereda_") || strings.Contains(name, "phinxlog")
	}), nil
}
