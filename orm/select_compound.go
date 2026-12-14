package orm

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
)

// SelectStatement é um SELECT do builder, com ou sem destinos de leitura.
type SelectStatement interface {
	compile(*selectSQL) string
	arity() int
	ordered() bool
	compound() bool
	hasCTEs() bool
}

// SelectFrom seleciona de uma consulta derivada com alias, na conexão externa.
// Atribua nomes únicos aos campos da projeção interna.
func SelectFrom[T any](db Queryer, source SelectStatement, alias string, targets func(*T) []any, fields ...Expr) SelectQuery[T] {
	q := Select(db, alias, targets, fields...)
	if source == nil {
		// Uma consulta vazia mantém o erro no caminho comum de Build.
		source = SelectQuery[T]{}
	}
	q.source = source
	return q
}

// Scalar usa um SELECT de uma coluna como expressão. Para um resultado portável,
// a consulta deve devolver no máximo uma linha, por exemplo com uma agregação.
func Scalar(query SelectStatement) Expr {
	return Expr{write: func(b *selectSQL) string {
		if query == nil || query.arity() != 1 {
			b.fail("subconsulta escalar exige uma coluna")
			return ""
		}
		return "(" + b.subquery(query) + ")"
	}}
}

func Exists(query SelectStatement) Predicate {
	return Predicate{Expr{write: func(b *selectSQL) string { return "EXISTS (" + b.subquery(query) + ")" }}}
}

func (b *selectSQL) subquery(query SelectStatement) string {
	if query == nil || query.ordered() {
		b.fail("subconsulta exige um SELECT sem ORDER BY")
		return ""
	}
	if query.hasCTEs() {
		b.fail("declare CTEs no SELECT externo para portabilidade")
		return ""
	}
	return query.compile(b)
}

func (q SelectQuery[T]) Distinct() SelectQuery[T] {
	q.distinct = true
	return q
}

// Union combina as linhas e elimina duplicatas. O ORDER BY do SELECT externo
// ordena o resultado completo. As consultas anexadas entram sem ORDER BY.
func (q SelectQuery[T]) Union(other SelectStatement) SelectQuery[T] {
	q.unions = append(slices.Clone(q.unions), selectUnion{query: other,kind:"UNION"})
	return q
}

// UnionAll combina as linhas preservando duplicatas.
func (q SelectQuery[T]) UnionAll(other SelectStatement) SelectQuery[T] {
	q.unions = append(slices.Clone(q.unions), selectUnion{query: other,kind:"UNION", all: true})
	return q
}

// Intersect retains rows present in both SELECTs, discarding duplicates.
func(q SelectQuery[T]) Intersect(other SelectStatement) SelectQuery[T] {
	return q.setOperation(other,"INTERSECT",false)
}

// Except removes rows present in the right SELECT, discarding duplicates.
func(q SelectQuery[T]) Except(other SelectStatement) SelectQuery[T] {
	return q.setOperation(other,"EXCEPT",false)
}

// IntersectAll preserves the minimum multiplicity of matching rows.
// The outer query must declare PostgreSQL or MySQL (8.0.31+).
func(q SelectQuery[T]) IntersectAll(other SelectStatement) SelectQuery[T] {
	return q.setOperation(other,"INTERSECT",true)
}

// ExceptAll subtracts multiplicities. The outer query must declare
// PostgreSQL or MySQL (8.0.31+).
func(q SelectQuery[T]) ExceptAll(other SelectStatement) SelectQuery[T] {
	return q.setOperation(other,"EXCEPT",true)
}

func(q SelectQuery[T]) setOperation(other SelectStatement,kind string,all bool) SelectQuery[T] {
	q.unions=append(slices.Clone(q.unions),selectUnion{query:other,kind:kind,all:all})
	return q
}

// Paginate conta as linhas da projeção resultante, incluindo GROUP BY, HAVING,
// DISTINCT e UNION. Nomeie as colunas da projeção e aplique uma ordem estável.
// O SELECT conserva a ordem declarada no builder.
func (q SelectQuery[T]) Paginate(ctx context.Context, dialect Dialect, req PageRequest) (Page[T], error) {
	var page Page[T]
	if !q.ordered() || dialect.limit == nil || q.db == nil || q.targets == nil {
		return page, errors.New("orm: página de SELECT exige ORDER BY, dialeto, conexão e destinos de leitura")
	}
	if req.Page < 1 || req.Limit < 1 {
		return page, errors.New("orm: PageRequest inválido; use PageSettings.Request")
	}
	// The pagination dialect also controls capability validation for
	// the data and count SELECT. Quoting remains opt-in.
	q=q.ForDialect(dialect)
	statement, args, err := q.Build()
	if err != nil {
		return page, err
	}
	page.Items = make([]T, 0)
	if req.Page-1 <= math.MaxInt/req.Limit {
		args = append(args, sql.Named("limit", req.Limit), sql.Named("offset", (req.Page-1)*req.Limit))
		page.Items, err = q.list(ctx, dialect.limit(statement), args...)
		if err != nil {
			return page, err
		}
	}
	q.order = nil
	b := q.compiler()
	prefix := q.compileCTEs(&b)
	statement = prefix + "SELECT COUNT(*) FROM (" + q.compileBody(&b) + ") AS vereda_count"
	if b.err != nil {
		return page, b.err
	}
	rows, err := q.db.QueryContext(ctx, statement, b.args...)
	if err != nil {
		return page, err
	}
	total, err := scanCount(rows)
	if err != nil {
		return page, err
	}
	req.Sort, req.Direction = "", ""
	return finishPage(page, req, total)
}
