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
)

// Column descreve uma coluna lida do banco.
type Column struct {
	Name       string // title
	Kind       string // "int", "string" ou "bool"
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

// Table é o esquema de uma tabela e das associações que o gerador usa.
type Table struct {
	Name          string // tags
	Columns       []Column
	BelongsTo     []BelongsTo
	BelongsToMany []BelongsToMany
}

// DisplayField segue o Cake: title, name ou label; sem nenhuma delas, a chave primária.
func (t Table) DisplayField() string {
	for _, candidate := range []string{"title", "name", "label"} {
		for _, c := range t.Columns {
			if c.Name == candidate {
				return c.Name
			}
		}
	}
	return "id"
}

// Introspect lê o esquema da tabela. dialect é "sqlite", "sqlserver" ou "mysql".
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
	if t.BelongsTo, err = s.foreignKeys(ctx, table); err != nil {
		return t, err
	}
	tables, err := s.tables(ctx)
	if err != nil {
		return t, err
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
		cols, err := s.columns(ctx, other)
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

type schemaReader interface {
	columns(ctx context.Context, table string) ([]Column, error)
	foreignKeys(ctx context.Context, table string) ([]BelongsTo, error)
	tables(ctx context.Context) ([]string, error)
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
		c.Kind, c.NotNull, c.PrimaryKey = kindOf(typ), notNull == 1, pk > 0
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
	idx, err := r.db.QueryContext(ctx, `SELECT il.name FROM pragma_index_list(?) il WHERE il."unique" = 1 AND il.origin <> 'pk'`, table)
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
	for _, n := range names {
		var col string
		var count int
		if err := r.db.QueryRowContext(ctx, `SELECT MIN(name), COUNT(*) FROM pragma_index_info(?)`, n).Scan(&col, &count); err != nil {
			return nil, err
		}
		for i := range cols {
			if count == 1 && cols[i].Name == col {
				cols[i].Unique = true
			}
		}
	}
	return cols, nil
}

func (r sqliteReader) foreignKeys(ctx context.Context, table string) ([]BelongsTo, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT "from", "table" FROM pragma_foreign_key_list(?) ORDER BY id`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BelongsTo
	for rows.Next() {
		var b BelongsTo
		if err := rows.Scan(&b.Column, &b.Target); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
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
           WHERE i.is_unique = 1 AND i.is_primary_key = 0 AND ic.object_id = c.object_id AND ic.column_id = c.column_id
             AND (SELECT COUNT(*) FROM sys.index_columns x WHERE x.object_id = i.object_id AND x.index_id = i.index_id) = 1)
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
		c.Kind, c.NotNull, c.PrimaryKey, c.Unique = kindOf(typ), !nullable, pk == 1, unique == 1
		if c.Kind == "string" && maxBytes > 0 {
			c.MaxLength = maxBytes
			if strings.HasPrefix(strings.ToLower(typ), "n") { // nvarchar guarda 2 bytes por caractere
				c.MaxLength = maxBytes / 2
			}
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (r sqlserverReader) foreignKeys(ctx context.Context, table string) ([]BelongsTo, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT pc.name, OBJECT_NAME(fkc.referenced_object_id)
FROM sys.foreign_key_columns fkc
JOIN sys.columns pc ON pc.object_id = fkc.parent_object_id AND pc.column_id = fkc.parent_column_id
WHERE fkc.parent_object_id = OBJECT_ID(@p1)
ORDER BY pc.column_id`, "dbo."+table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BelongsTo
	for rows.Next() {
		var b BelongsTo
		if err := rows.Scan(&b.Column, &b.Target); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r sqlserverReader) tables(ctx context.Context) ([]string, error) {
	return stringList(ctx, r.db, `SELECT name FROM sys.tables ORDER BY name`)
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
		c.Kind = kindOf(typ)
		if c.Kind != "string" {
			c.MaxLength = 0
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (r mysqlReader) foreignKeys(ctx context.Context, table string) ([]BelongsTo, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT COLUMN_NAME, REFERENCED_TABLE_NAME FROM information_schema.KEY_COLUMN_USAGE
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND REFERENCED_TABLE_NAME IS NOT NULL
ORDER BY ORDINAL_POSITION`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BelongsTo
	for rows.Next() {
		var b BelongsTo
		if err := rows.Scan(&b.Column, &b.Target); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r mysqlReader) tables(ctx context.Context) ([]string, error) {
	return stringList(ctx, r.db, `SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME <> 'vereda_migrations' ORDER BY TABLE_NAME`)
}
