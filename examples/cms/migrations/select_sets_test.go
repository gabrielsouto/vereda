package migrations_test

import (
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestSetOperationsSQLite(t *testing.T) {
	db:=openSQLite(t)
	ctx:=t.Context()
	for _,s:=range []string{
		"CREATE TABLE numbers (id INTEGER PRIMARY KEY, value INTEGER)",
		"INSERT INTO numbers VALUES (1,1),(2,2),(3,2),(4,3),(5,4)",
	}{if _,err:=db.ExecContext(ctx,s);err!=nil{t.Fatal(err)}}
	base:=orm.Select[int](db,"numbers",func(v *int)[]any{return []any{v}},orm.Col("value"))
	a:=base.Where(orm.Lte(orm.Col("id"),orm.Value(3)))
	b:=base.Where(orm.Between(orm.Col("id"),orm.Value(3),orm.Value(4)))
	c:=base.Where(orm.Gte(orm.Col("id"),orm.Value(4)))
	for _,tc:=range []struct{q orm.SelectQuery[int];want []int}{
		{a.Intersect(b),[]int{2}},
		{a.Except(b),[]int{1}},
		{a.Union(b).Intersect(c),[]int{3}},
		{a.Union(b.Intersect(c)),[]int{1,2,3}},
	}{
		got,err:=tc.q.OrderBy(orm.Col("value"),false).All(ctx)
		if err!=nil||!reflect.DeepEqual(got,tc.want){t.Fatal(got,err,tc.want)}
	}
	page,err:=a.Union(b).Except(c).OrderBy(orm.Col("value"),false).Paginate(ctx,orm.SQLite,orm.PageRequest{Page:2,Limit:1})
	if err!=nil||page.Paging.TotalCount!=2||!reflect.DeepEqual(page.Items,[]int{2}){t.Fatal(page,err)}
}
