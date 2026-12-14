package orm

import (
	"fmt"
	"slices"
)

func aggregate(name string, column Expr) Expr {
	return Expr{write: func(b *selectSQL) string { return name + "(" + b.expr(column) + ")" }}
}

func Sum(column Expr) Expr { return aggregate("SUM", column) }
func Avg(column Expr) Expr { return aggregate("AVG", column) }
func Min(column Expr) Expr { return aggregate("MIN", column) }
func Max(column Expr) Expr { return aggregate("MAX", column) }

// CastDecimal seleciona afinidade numérica com precisão e escala explícitas.
// O dialeto define a exatidão da conversão e da aritmética resultante.
func CastDecimal(column Expr, precision, scale int) Expr {
	return Expr{write: func(b *selectSQL) string {
		if precision < 1 || precision > 38 || scale < 0 || scale > precision {
			b.fail("precisão ou escala de DECIMAL inválida")
			return ""
		}
		return fmt.Sprintf("CAST(%s AS DECIMAL(%d,%d))", b.expr(column), precision, scale)
	}}
}

func comparison(operator string, left, right Expr) Predicate {
	return Predicate{Expr{write: func(b *selectSQL) string {
		return b.expr(left) + " " + operator + " " + b.expr(right)
	}}}
}

func Ne(left, right Expr) Predicate  { return comparison("<>", left, right) }
func Lt(left, right Expr) Predicate  { return comparison("<", left, right) }
func Lte(left, right Expr) Predicate { return comparison("<=", left, right) }
func Gt(left, right Expr) Predicate  { return comparison(">", left, right) }
func Gte(left, right Expr) Predicate { return comparison(">=", left, right) }

// Like usa o padrão SQL, com curingas interpretados pelo banco. Para comparar
// texto literal, use Eq. Passe o padrão como Value para vinculá-lo ao SQL.
func Like(column, pattern Expr) Predicate { return comparison("LIKE", column, pattern) }

// In testa a presença em uma lista de expressões. Uma lista vazia é falsa e
// não vincula parâmetros. Use Values para uma lista de valores da aplicação.
func In(column Expr, values ...Expr) Predicate {
	items := slices.Clone(values)
	return Predicate{Expr{write: func(b *selectSQL) string {
		if len(items) == 0 {
			return "1 = 0"
		}
		return b.expr(column) + " IN (" + b.expressions(items) + ")"
	}}}
}

// Values converte uma lista Go em expressões parametrizadas. O tipo de cada
// valor segue para database/sql sem conversão em texto.
func Values[T any](values ...T) []Expr {
	expressions := make([]Expr, len(values))
	for i, value := range values {
		expressions[i] = Value(value)
	}
	return expressions
}

func IsNull(column Expr) Predicate {
	return Predicate{Expr{write: func(b *selectSQL) string { return b.expr(column) + " IS NULL" }}}
}

// Not nega a condição inteira e preserva a lógica de três valores do SQL.
func Not(condition Predicate) Predicate {
	return Predicate{Expr{write: func(b *selectSQL) string { return "NOT (" + b.expr(condition.Expr) + ")" }}}
}

func Between(column, from, to Expr) Predicate {
	return Predicate{Expr{write: func(b *selectSQL) string {
		return b.expr(column) + " BETWEEN " + b.expr(from) + " AND " + b.expr(to)
	}}}
}

func NotIn(column Expr, values ...Expr) Predicate { return Not(In(column, values...)) }

// InSubquery testa a presença em um SELECT de uma coluna. O SQL preserva
// a lógica de três valores para NULL, inclusive sob Not.
func InSubquery(column Expr, query SelectStatement) Predicate {
	return Predicate{Expr{write: func(b *selectSQL) string {
		if query == nil || query.arity() != 1 {
			b.fail("IN com subconsulta exige uma coluna")
			return ""
		}
		return b.expr(column) + " IN (" + b.subquery(query) + ")"
	}}}
}

// TupleEq e TupleIn usam AND/OR em vez da sintaxe (a,b) IN ((x,y),...),
// que não existe no SQL Server. A expansão conserva a lógica SQL de NULL.
func TupleEq(left, right []Expr) Predicate {
	a, c := slices.Clone(left), slices.Clone(right)
	return Predicate{Expr{write: func(b *selectSQL) string {
		if len(a) == 0 || len(a) != len(c) {
			b.fail("tupla exige a mesma quantidade de campos e valores")
			return ""
		}
		predicates := make([]Predicate, len(a))
		for i := range a {
			predicates[i] = Eq(a[i], c[i])
		}
		return b.expr(And(predicates...).Expr)
	}}}
}

func TupleIn(columns []Expr, tuples ...[]Expr) Predicate {
	predicates := make([]Predicate, len(tuples))
	for i, tuple := range tuples {
		predicates[i] = TupleEq(columns, tuple)
	}
	return Predicate{Expr{write: func(b *selectSQL) string {
		if len(columns) == 0 {
			b.fail("tupla sem campos")
			return ""
		}
		if len(predicates) == 0 {
			return "1 = 0"
		}
		return b.expr(Or(predicates...).Expr)
	}}}
}
