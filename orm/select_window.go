package orm

import (
	"slices"
	"strconv"
	"strings"
)

// WindowSort define a ordenação dentro de OVER, independente do ORDER BY
// que determina a ordem final dos registros.
type WindowSort struct {
	Field Expr
	Descending bool
}

// RowsFrame define limites relativos à linha corrente. Negativos significam
// PRECEDING, positivos FOLLOWING e zero CURRENT ROW. Nil representa
// UNBOUNDED PRECEDING no início ou UNBOUNDED FOLLOWING no fim.
type RowsFrame struct {
	Start, End *int
}

type WindowSpec struct {
	PartitionBy []Expr
	OrderBy []WindowSort
	Rows *RowsFrame
}

// Over aplica uma janela a uma expressão de agregação. A janela é copiada,
// permitindo reutilizar o SELECT original sem alterar consultas derivadas.
func Over(expression Expr, window WindowSpec) Expr {
	return windowExpression(expression, window, false)
}

func RowNumber(window WindowSpec) Expr { return rankingWindow("ROW_NUMBER", window) }
func Rank(window WindowSpec) Expr { return rankingWindow("RANK", window) }
func DenseRank(window WindowSpec) Expr { return rankingWindow("DENSE_RANK", window) }

func rankingWindow(name string, window WindowSpec) Expr {
	expr := Expr{write: func(*selectSQL) string { return name + "()" }}
	return windowExpression(expr, window, true)
}

func windowExpression(expression Expr, window WindowSpec, ranking bool) Expr {
	partitions := slices.Clone(window.PartitionBy)
	order := slices.Clone(window.OrderBy)
	var frame string
	var invalidFrame bool
	if window.Rows != nil {
		start, end := window.Rows.Start, window.Rows.End
		invalidFrame = start != nil && end != nil && *start > *end
		frame = "ROWS BETWEEN " + frameBound(start, true) + " AND " + frameBound(end, false)
	}
	return Expr{write: func(b *selectSQL) string {
		if invalidFrame || ranking && (len(order) == 0 || frame != "") || frame != "" && len(order) == 0 {
			b.fail("janela exige ordenação e limites compatíveis com a função")
			return ""
		}
		value := b.expr(expression)
		var clauses []string
		if len(partitions) > 0 {
			clauses = append(clauses, "PARTITION BY " + b.expressions(partitions))
		}
		if len(order) > 0 {
			var terms []string
			for _, term := range order {
				direction := " ASC"
				if term.Descending {
					direction = " DESC"
				}
				terms = append(terms, b.expr(term.Field)+direction)
			}
			clauses = append(clauses, "ORDER BY "+strings.Join(terms, ", "))
		}
		if frame != "" {
			clauses = append(clauses, frame)
		}
		return value + " OVER (" + strings.Join(clauses, " ") + ")"
	}}
}

func frameBound(offset *int, start bool) string {
	if offset == nil {
		if start {
			return "UNBOUNDED PRECEDING"
		}
		return "UNBOUNDED FOLLOWING"
	}
	switch {
	case *offset < 0:
		return strings.TrimPrefix(strconv.Itoa(*offset), "-") + " PRECEDING"
	case *offset > 0:
		return strconv.Itoa(*offset) + " FOLLOWING"
	default:
		return "CURRENT ROW"
	}
}
