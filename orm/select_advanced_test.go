package orm

import (
	"database/sql"
	"reflect"
	"testing"
)

func TestSelectCTEWindowAndTuple(t *testing.T) {
	base := Select[int](nil, "sales", nil, Col("team"), Col("amount")).
		Where(Between(Col("amount"), Value(1), Value(40)))
	next := Select[int](nil, "eligible", nil, Col("team"))
	zero := 0
	spec := WindowSpec{PartitionBy: []Expr{Col("team")}, OrderBy: []WindowSort{{Field: Col("amount"), Descending: true}}}
	query := Select[int](nil, "eligible", nil, RowNumber(spec).As("rn"),
		Over(Sum(Col("amount")), WindowSpec{OrderBy: []WindowSort{{Field: Col("amount")}}, Rows: &RowsFrame{End: &zero}})).
		WithCTE("eligible", base, "team", "amount").
		Where(InSubquery(Col("team"), next), TupleIn([]Expr{Col("team"), Col("amount")}, []Expr{Value("A"), Value(10)}))
	statement, args, err := query.Build()
	want := "WITH eligible (team, amount) AS (SELECT team, amount FROM sales WHERE amount BETWEEN @qb0 AND @qb1) " +
		"SELECT ROW_NUMBER() OVER (PARTITION BY team ORDER BY amount DESC) AS rn, SUM(amount) OVER (ORDER BY amount ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) " +
		"FROM eligible WHERE team IN (SELECT team FROM eligible) AND ((team = @qb2 AND amount = @qb3))"
	if err != nil || statement != want || !reflect.DeepEqual(args, []any{sql.Named("qb0", 1), sql.Named("qb1", 40), sql.Named("qb2", "A"), sql.Named("qb3", 10)}) {
		t.Fatalf("SELECT: %q %#v (%v)", statement, args, err)
	}
	if got, _, err := base.Build(); err != nil || got != "SELECT team, amount FROM sales WHERE amount BETWEEN @qb0 AND @qb1" {
		t.Fatalf("consulta original alterada: %q (%v)", got, err)
	}
}

func TestSelectAdvancedInvalid(t *testing.T) {
	id := Col("id")
	base := Select[int](nil, "items", nil, id)
	from, to := 2, 1
	for _, q := range []SelectQuery[int]{
		base.WithCTE("bad name", base),
		base.WithCTE("items", base).WithCTE("ITEMS", base),
		base.WithCTE("c", nil),
		base.WithCTE("c", base, "id", "extra"),
		base.WithCTE("c", base.OrderBy(id, false)),
		base.Where(InSubquery(id, Select[int](nil, "items", nil, id, id))),
		base.Where(TupleEq([]Expr{id}, nil)),
		base.Where(TupleIn(nil)),
		Select[int](nil, "items", nil, RowNumber(WindowSpec{})),
		Select[int](nil, "items", nil, Over(Sum(id), WindowSpec{OrderBy: []WindowSort{{Field: id}}, Rows: &RowsFrame{Start: &from, End: &to}})),
		SelectFrom[int](nil, base.WithCTE("c", base), "nested", nil, id),
	} {
		if statement, args, err := q.Build(); err == nil || statement != "" || args != nil {
			t.Fatalf("consulta inválida: %q %#v (%v)", statement, args, err)
		}
	}
}
