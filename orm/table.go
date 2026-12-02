// Package orm carrega entidades com uma associação belongsTo obrigatória e grava linhas novas.
package orm

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

// Queryer é implementada por *sql.DB e *sql.Tx.
type Queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// Projection descreve colunas e os destinos de Scan, na mesma ordem.
// Nomes de tabela e coluna são identificadores definidos no código da aplicação.
type Projection[T any] struct {
	Name    string
	Columns []string
	Targets func(*T) []any
}

func (p Projection[T]) columnsSQL() string {
	qualified := make([]string, len(p.Columns))
	for i, col := range p.Columns {
		qualified[i] = p.Name + "." + col
	}
	return strings.Join(qualified, ", ")
}

type Table[T any] struct {
	DB Queryer
	// Dialect escreve o SQL que muda entre bancos. Só a paginação precisa dele por enquanto.
	Dialect Dialect
	Projection[T]
}

// BelongsTo liga uma chave estrangeira obrigatória à coluna id da tabela de destino.
type BelongsTo[T any] struct {
	ForeignKey string
	Projection[T]
}

type Query[T any] struct {
	table     Table[T]
	related   *BelongsTo[T]
	orderByID bool
}

func (t Table[T]) Find() Query[T] {
	return Query[T]{table: t}
}

// Contain seleciona a associação a carregar junto com a entidade.
func (q Query[T]) Contain(related BelongsTo[T]) Query[T] {
	q.related = &related
	return q
}

func (q Query[T]) OrderByID() Query[T] {
	q.orderByID = true
	return q
}

// from devolve a tabela principal e o JOIN da associação escolhida com Contain.
func (q Query[T]) from() string {
	t := q.table
	from := t.Name
	if r := q.related; r != nil {
		from += " INNER JOIN " + r.Name + " ON " + t.Name + "." + r.ForeignKey + " = " + r.Name + ".id"
	}
	return from
}

func (q Query[T]) statement(column string) string {
	t := q.table
	columns := t.columnsSQL()
	if r := q.related; r != nil {
		columns += ", " + r.columnsSQL()
	}
	statement := "SELECT " + columns + " FROM " + q.from()
	if column != "" {
		statement += " WHERE " + t.Name + "." + column + " = @lookup"
	}
	if q.orderByID {
		statement += " ORDER BY " + t.Name + ".id ASC"
	}
	return statement
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// OneBy busca pela chave única indicada pela Table. O valor segue como parâmetro SQL.
// Uma busca sem resultado devolve sql.ErrNoRows.
func (q Query[T]) OneBy(ctx context.Context, column string, value any) (T, error) {
	var item T
	if !identifier.MatchString(column) {
		return item, fmt.Errorf("orm: coluna inválida %q", column)
	}
	rows, err := q.table.DB.QueryContext(ctx, q.statement(column), sql.Named("lookup", value))
	if err != nil {
		return item, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return item, err
		}
		return item, sql.ErrNoRows
	}
	err = q.scan(rows, &item)
	return item, err
}

// Column é um par coluna/valor de uma linha a inserir.
type Column struct {
	Name  string
	Value any
}

// Insert grava uma linha na tabela. Cada valor segue como parâmetro nomeado com
// o nome da coluna: INSERT INTO articles (title) VALUES (@title).
// A chave primária fica a cargo do banco (IDENTITY no SQL Server, rowid no SQLite).
func (t Table[T]) Insert(ctx context.Context, columns ...Column) error {
	names := make([]string, len(columns))
	params := make([]string, len(columns))
	args := make([]any, len(columns))
	for i, c := range columns {
		if !identifier.MatchString(c.Name) {
			return fmt.Errorf("orm: coluna inválida %q", c.Name)
		}
		names[i] = c.Name
		params[i] = "@" + c.Name
		args[i] = sql.Named(c.Name, c.Value)
	}
	statement := "INSERT INTO " + t.Name + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(params, ", ") + ")"
	_, err := t.DB.ExecContext(ctx, statement, args...)
	return err
}

// UpdateByID grava as colunas indicadas na linha de id informado:
// UPDATE articles SET title = @title WHERE articles.id = @pk.
// Como o save() do Cake, só as colunas alteradas devem ser passadas; sem colunas, não há comando.
func (t Table[T]) UpdateByID(ctx context.Context, id any, columns ...Column) error {
	if len(columns) == 0 {
		return nil
	}
	sets := make([]string, len(columns))
	args := make([]any, 0, len(columns)+1)
	for i, c := range columns {
		if !identifier.MatchString(c.Name) || c.Name == "pk" {
			return fmt.Errorf("orm: coluna inválida %q", c.Name)
		}
		sets[i] = c.Name + " = @" + c.Name
		args = append(args, sql.Named(c.Name, c.Value))
	}
	args = append(args, sql.Named("pk", id))
	_, err := t.DB.ExecContext(ctx, "UPDATE "+t.Name+" SET "+strings.Join(sets, ", ")+" WHERE "+t.Name+".id = @pk", args...)
	return err
}

// DeleteByID apaga a linha de id informado, como o delete() do Cake.
// Devolve sql.ErrNoRows quando nenhuma linha foi apagada.
func (t Table[T]) DeleteByID(ctx context.Context, id any) error {
	res, err := t.DB.ExecContext(ctx, "DELETE FROM "+t.Name+" WHERE "+t.Name+".id = @pk", sql.Named("pk", id))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ExistsBy informa se alguma linha tem o valor na coluna, como o isUnique() do Cake precisa.
func (t Table[T]) ExistsBy(ctx context.Context, column string, value any) (bool, error) {
	return t.exists(ctx, t.Name, column, value)
}

// RelatedExists informa se a linha de destino da associação existe, como o existsIn() do Cake.
func (t Table[T]) RelatedExists(ctx context.Context, related BelongsTo[T], id any) (bool, error) {
	return t.exists(ctx, related.Name, "id", id)
}

// Option é um par valor/rótulo para um <select>, como cada item de find('list') no Cake.
type Option struct {
	Value string
	Label string
}

// RelatedList lista id e rótulo da tabela de destino da associação, ordenados
// pelo rótulo: o find('list', valueField: ...) do Cake.
func (t Table[T]) RelatedList(ctx context.Context, related BelongsTo[T], labelColumn string) ([]Option, error) {
	if !identifier.MatchString(labelColumn) {
		return nil, fmt.Errorf("orm: coluna inválida %q", labelColumn)
	}
	r := related.Name
	rows, err := t.DB.QueryContext(ctx, "SELECT "+r+".id, "+r+"."+labelColumn+" FROM "+r+" ORDER BY "+r+"."+labelColumn+" ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	options := make([]Option, 0)
	for rows.Next() {
		var o Option
		if err := rows.Scan(&o.Value, &o.Label); err != nil {
			return nil, err
		}
		options = append(options, o)
	}
	return options, rows.Err()
}

func (t Table[T]) exists(ctx context.Context, table, column string, value any) (bool, error) {
	if !identifier.MatchString(column) {
		return false, fmt.Errorf("orm: coluna inválida %q", column)
	}
	rows, err := t.DB.QueryContext(ctx, "SELECT 1 FROM "+table+" WHERE "+table+"."+column+" = @lookup", sql.Named("lookup", value))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	found := rows.Next()
	return found, rows.Err()
}

func (q Query[T]) scan(rows *sql.Rows, item *T) error {
	targets := q.table.Targets(item)
	if q.related != nil {
		targets = append(targets, q.related.Targets(item)...)
	}
	return rows.Scan(targets...)
}

func (q Query[T]) All(ctx context.Context) ([]T, error) {
	return q.list(ctx, q.statement(""))
}

func (q Query[T]) list(ctx context.Context, statement string, args ...any) ([]T, error) {
	rows, err := q.table.DB.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]T, 0)
	for rows.Next() {
		var item T
		if err := q.scan(rows, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
