package migrations_test

import (
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestAdvancedSelectSQLite(t *testing.T) {
	ctx, db := t.Context(), openSQLite(t)
	for _, statement := range []string{
		"CREATE TABLE sales(id INTEGER PRIMARY KEY, team TEXT, amount INTEGER)",
		"INSERT INTO sales VALUES(1,'A',10),(2,'A',30),(3,'B',20),(4,'B',5),(5,'A',NULL)",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	type row struct { ID, Rank, Total int }
	id, team, amount := orm.Col("id"), orm.Col("team"), orm.Col("amount")
	filtered := orm.Select[int](nil, "sales", nil, id, team, amount).
		Where(orm.Between(amount, orm.Value(5), orm.Value(30)))
	spec := orm.WindowSpec{PartitionBy: []orm.Expr{team}, OrderBy: []orm.WindowSort{{Field: amount, Descending: true}}}
	zero := 0
	running := spec
	running.Rows = &orm.RowsFrame{End: &zero}
	query := orm.Select[row](db, "eligible", func(r *row) []any { return []any{&r.ID, &r.Rank, &r.Total} },
		id, orm.RowNumber(spec).As("rn"), orm.Over(orm.Sum(amount), running).As("total")).
		WithCTE("eligible", filtered).
		OrderBy(id, false)
	want := []row{{1, 2, 40}, {2, 1, 30}, {3, 1, 20}, {4, 2, 25}}
	if got, err := query.All(ctx); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("janela: %+v (%v)", got, err)
	}
	page, err := query.Paginate(ctx, orm.SQLite, orm.PageRequest{Page: 2, Limit: 2})
	if err != nil || page.Paging.TotalCount != 4 || !reflect.DeepEqual(page.Items, want[2:]) {
		t.Fatalf("paginação: %+v (%v)", page, err)
	}
	ids := orm.Select[int](db, "sales", func(i *int) []any { return []any{i} }, id).
		Where(orm.TupleIn([]orm.Expr{team, amount}, []orm.Expr{orm.Value("A"), orm.Value(30)}, []orm.Expr{orm.Value("B"), orm.Value(5)})).
		OrderBy(id, false)
	if got, err := ids.All(ctx); err != nil || !reflect.DeepEqual(got, []int{2, 4}) {
		t.Fatalf("tuplas: %v (%v)", got, err)
	}
}
