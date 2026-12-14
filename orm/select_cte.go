package orm

import (
	"slices"
	"strings"
)

type selectCTE struct {
	name string
	query SelectStatement
	columns []string
}

// WithCTE acrescenta uma expressão de tabela comum não recursiva ao SELECT.
// Os nomes são locais à consulta, e CTEs podem depender das declaradas antes.
// Nomeie as colunas na projeção ou informe a lista explicitamente. Para
// portabilidade com SQL Server, declare as CTEs no SELECT mais externo.
func (q SelectQuery[T]) WithCTE(name string, query SelectStatement, columns ...string) SelectQuery[T] {
	q.ctes = append(slices.Clone(q.ctes), selectCTE{name: name, query: query, columns: slices.Clone(columns)})
	return q
}

func (q SelectQuery[T]) compileCTEs(b *selectSQL) string {
	if len(q.ctes) == 0 {
		return ""
	}
	seen := make(map[string]bool, len(q.ctes))
	parts := make([]string, 0, len(q.ctes))
	for _, cte := range q.ctes {
		key := strings.ToLower(cte.name)
		if seen[key] {
			b.fail("nome de CTE duplicado")
			return ""
		}
		seen[key] = true
		name := b.identifier(cte.name, false)
		if cte.query == nil {
			b.fail("CTE sem SELECT")
			return ""
		}
		if len(cte.columns) > 0 {
			if len(cte.columns) != cte.query.arity() {
				b.fail("CTE exige uma coluna para cada campo da projeção")
				return ""
			}
			if err := validateColumnNames(cte.columns); err != nil {
				b.fail(err.Error())
				return ""
			}
			names := make([]string,len(cte.columns))
			for i, column := range cte.columns {
				names[i] = b.identifier(column,false)
			}
			name += " (" + strings.Join(names, ", ") + ")"
		}
		parts = append(parts, name+" AS ("+b.subquery(cte.query)+")")
	}
	return "WITH " + strings.Join(parts, ", ") + " "
}
