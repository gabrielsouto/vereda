package orm

import (
	"context"
	"database/sql"
	"fmt"
	"iter"
	"slices"
	"strings"
)

// Expr representa uma coluna, um valor ou uma expressão de seleção.
type Expr struct {
	write func(*selectSQL) string
}

// Predicate representa uma condição em WHERE, JOIN ou HAVING.
type Predicate struct {
	Expr
}

// Col identifica uma coluna, com qualificador opcional. Valores recebidos da
// requisição devem usar Value para chegar ao banco como parâmetros.
func Col(name string) Expr {
	return Expr{write: func(b *selectSQL) string { return b.identifier(name, true) }}
}

func Value(value any) Expr {
	return Expr{write: func(b *selectSQL) string {
		name := fmt.Sprintf("qb%d", len(b.args))
		b.args = append(b.args, sql.Named(name, value))
		return "@" + name
	}}
}

func Count(column Expr) Expr {
	return aggregate("COUNT", column)
}

// As dá um nome a uma expressão na projeção do SELECT.
func (expr Expr) As(alias string) Expr {
	return Expr{write: func(b *selectSQL) string { return b.expr(expr) + " AS " + b.identifier(alias, false) }}
}

func Eq(left, right Expr) Predicate {
	return comparison("=", left, right)
}

func And(predicates ...Predicate) Predicate { return group(" AND ", predicates) }
func Or(predicates ...Predicate) Predicate  { return group(" OR ", predicates) }

func group(operator string, predicates []Predicate) Predicate {
	conditions := slices.Clone(predicates)
	return Predicate{Expr{write: func(b *selectSQL) string {
		if len(conditions) == 0 {
			b.fail("grupo de condições vazio")
		}
		return "(" + b.predicates(conditions, operator) + ")"
	}}}
}

type selectJoin struct {
	kind, table string
	on          Predicate
}

type selectUnion struct {
	query SelectStatement
	kind string
	all   bool
}

type sortTerm struct {
	expr Expr
	desc bool
}

// SelectQuery monta uma projeção tipada. Cada método devolve uma consulta que
// pode ser modificada sem interferir na consulta de origem.
type SelectQuery[T any] struct {
	db       Queryer
	table    string
	source   SelectStatement
	targets  func(*T) []any
	fields   []Expr
	joins    []selectJoin
	where    []Predicate
	group    []Expr
	having   []Predicate
	order    []sortTerm
	distinct bool
	unions   []selectUnion
	ctes     []selectCTE
	quoted   bool
	quote    func(string) string
	dialect Dialect
	dialectSet bool
}

// Select inicia uma consulta. targets informa os destinos de Scan na mesma
// ordem dos campos. Para uma entidade com associações, use Table.Find e Contain.
func Select[T any](db Queryer, table string, targets func(*T) []any, fields ...Expr) SelectQuery[T] {
	return SelectQuery[T]{db: db, table: table, targets: targets, fields: slices.Clone(fields)}
}

func (q SelectQuery[T]) InnerJoin(table string, on Predicate) SelectQuery[T] {
	q.joins = append(slices.Clone(q.joins), selectJoin{kind: "INNER", table: table, on: on})
	return q
}

func (q SelectQuery[T]) LeftJoin(table string, on Predicate) SelectQuery[T] {
	q.joins = append(slices.Clone(q.joins), selectJoin{kind: "LEFT", table: table, on: on})
	return q
}

func (q SelectQuery[T]) Where(predicates ...Predicate) SelectQuery[T] {
	q.where = append(slices.Clone(q.where), predicates...)
	return q
}

func (q SelectQuery[T]) GroupBy(fields ...Expr) SelectQuery[T] {
	q.group = append(slices.Clone(q.group), fields...)
	return q
}

func (q SelectQuery[T]) Having(predicates ...Predicate) SelectQuery[T] {
	q.having = append(slices.Clone(q.having), predicates...)
	return q
}

func (q SelectQuery[T]) OrderBy(field Expr, descending bool) SelectQuery[T] {
	q.order = append(slices.Clone(q.order), sortTerm{expr: field, desc: descending})
	return q
}

// QuoteIdentifiers enables identifier quoting for the entire SELECT,
// including aliases, CTEs and nested SELECTs. Names remain restricted to
// identifiers, not arbitrary SQL. Values must still use Value.
// Without this option Build preserves the historical unquoted SQL.
func (q SelectQuery[T]) QuoteIdentifiers(d Dialect) SelectQuery[T] {
	q.quoted = true
	q.quote = d.quoteIdentifier
	return q.ForDialect(d)
}

// ForDialect enables dialect-specific capabilities without forcing quoting.
// Use MySQL or PostgreSQL for INTERSECT ALL and EXCEPT ALL.
func(q SelectQuery[T]) ForDialect(d Dialect) SelectQuery[T] {
	q.dialect=d
	q.dialectSet=true
	if q.quoted {q.quote=d.quoteIdentifier}
	return q
}

func (q SelectQuery[T]) compiler() selectSQL {
	b := selectSQL{quote:q.quote,setAll:q.dialect.setAll}
	if q.dialectSet && q.dialect.limit==nil {b.fail("dialeto inválido para SELECT")}
	if q.quoted && q.quote == nil {
		b.fail("dialeto inválido para quoting de identificadores")
	}
	return b
}

// Build devolve o SQL e os parâmetros. No MySQL, use a conexão Positional.
func (q SelectQuery[T]) Build() (string, []any, error) {
	b := q.compiler()
	statement := q.compile(&b)
	if b.err != nil {
		return "", nil, b.err
	}
	return statement, b.args, nil
}

func (q SelectQuery[T]) arity() int     { return len(q.fields) }
func (q SelectQuery[T]) ordered() bool  { return len(q.order) > 0 }
func (q SelectQuery[T]) compound() bool { return len(q.unions) > 0 }
func (q SelectQuery[T]) hasCTEs() bool  { return len(q.ctes) > 0 }

func (q SelectQuery[T]) compile(b *selectSQL) string {
	prefix := q.compileCTEs(b)
	return prefix + q.compileBody(b)
}

func (q SelectQuery[T]) compileBody(b *selectSQL) string {
	if len(q.fields) == 0 {
		b.fail("SELECT sem campos")
		return ""
	}
	var statement strings.Builder
	statement.WriteString("SELECT ")
	if q.distinct {
		statement.WriteString("DISTINCT ")
	}
	statement.WriteString(b.expressions(q.fields) + " FROM ")
	if q.source == nil {
		statement.WriteString(b.identifier(q.table, true))
	} else {
		statement.WriteString("(" + b.subquery(q.source) + ") AS " + b.identifier(q.table, false))
	}
	for _, join := range q.joins {
		statement.WriteString(" " + join.kind + " JOIN " + b.identifier(join.table, true) + " ON " + b.expr(join.on.Expr))
	}
	if len(q.where) > 0 {
		statement.WriteString(" WHERE " + b.predicates(q.where, " AND "))
	}
	if len(q.group) > 0 {
		statement.WriteString(" GROUP BY " + b.expressions(q.group))
	}
	if len(q.having) > 0 {
		statement.WriteString(" HAVING " + b.predicates(q.having, " AND "))
	}
	for i, union := range q.unions {
		if union.query == nil || union.query.arity() != q.arity() {
			b.fail("operação de conjunto exige projeções com a mesma quantidade de campos")
			break
		}
		if union.all && union.kind!="UNION" && !b.setAll {
			b.fail("INTERSECT ALL/EXCEPT ALL exige dialeto compatível: PostgreSQL ou MySQL")
			break
		}
		// SQL engines disagree about INTERSECT precedence. Preserve the
		// builder's explicit left-to-right order when it follows another
		// kind of set operation, just as nested right operands are grouped.
		if i>0 && union.kind=="INTERSECT" && q.unions[i-1].kind!="INTERSECT" {
			left:=statement.String()
			statement.Reset()
			statement.WriteString("SELECT * FROM ("+left+") AS "+b.identifier("vereda_set_left",false))
		}
		statement.WriteString(" "+union.kind+" ")
		if union.all {
			statement.WriteString("ALL ")
		}
		operand := b.subquery(union.query)
		if union.query.compound() {
			operand = "SELECT * FROM (" + operand + ") AS "+b.identifier("vereda_union",false)
		}
		statement.WriteString(operand)
	}
	if len(q.order) > 0 {
		terms := make([]string, 0, len(q.order))
		for _, order := range q.order {
			direction := " ASC"
			if order.desc {
				direction = " DESC"
			}
			terms = append(terms, b.expr(order.expr)+direction)
		}
		statement.WriteString(" ORDER BY " + strings.Join(terms, ", "))
	}
	return statement.String()
}

func (q SelectQuery[T]) All(ctx context.Context) ([]T, error) {
	statement, args, err := q.Build()
	if err != nil {
		return nil, err
	}
	return q.list(ctx, statement, args...)
}

func (q SelectQuery[T]) list(ctx context.Context, statement string, args ...any) ([]T, error) {
	rows, err := q.open(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	return scanList(rows, q.scan)
}

func (q SelectQuery[T]) open(ctx context.Context, statement string, args ...any) (*sql.Rows, error) {
	if q.db == nil || q.targets == nil {
		return nil, fmt.Errorf("orm: SELECT exige conexão e destinos de leitura")
	}
	return q.db.QueryContext(ctx, statement, args...)
}

func (q SelectQuery[T]) scan(rows *sql.Rows, item *T) error {
	return rows.Scan(q.targets(item)...)
}

// Iter executa o SELECT a cada percurso e fecha o cursor ao encerrar o consumo.
func (q SelectQuery[T]) Iter(ctx context.Context) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		statement, args, err := q.Build()
		if err != nil {
			yield(zero, err)
			return
		}
		rows, err := q.open(ctx, statement, args...)
		if err != nil {
			yield(zero, err)
			return
		}
		scanRows(rows, q.scan)(yield)
	}
}

type selectSQL struct {
	args []any
	err  error
	quote func(string) string
	setAll bool
}

func (b *selectSQL) fail(message string) {
	if b.err == nil {
		b.err = fmt.Errorf("orm: %s", message)
	}
}

func (b *selectSQL) identifier(name string, qualified bool) string {
	parts := strings.Split(name, ".")
	if !qualified && len(parts) != 1 {
		b.fail(fmt.Sprintf("alias inválido %q", name))
		return ""
	}
	for i, part := range parts {
		if !identifier.MatchString(part) {
			b.fail(fmt.Sprintf("identificador inválido %q", name))
			return ""
		}
		if b.quote != nil {
			parts[i] = b.quote(part)
		}
	}
	return strings.Join(parts, ".")
}

func (b *selectSQL) expr(e Expr) string {
	if e.write == nil {
		b.fail("expressão vazia")
		return ""
	}
	return e.write(b)
}

func (b *selectSQL) expressions(fields []Expr) string {
	items := make([]string, 0, len(fields))
	for _, field := range fields {
		items = append(items, b.expr(field))
	}
	return strings.Join(items, ", ")
}

func (b *selectSQL) predicates(predicates []Predicate, separator string) string {
	items := make([]string, 0, len(predicates))
	for _, predicate := range predicates {
		items = append(items, b.expr(predicate.Expr))
	}
	return strings.Join(items, separator)
}
