package migrations_test

import (
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestQuotedSelectPagination(t *testing.T) {
	db:=openSQLite(t)
	ctx:=t.Context()
	for _,s:=range []string{`CREATE TABLE "Order" ("ID" INTEGER PRIMARY KEY, "Select" INTEGER NOT NULL)`,`INSERT INTO "Order" VALUES (1,8),(2,7),(3,9)`} {
		if _,err:=db.ExecContext(ctx,s);err!=nil{t.Fatal(err)}
	}
	sub:=orm.Select[int](nil,"Order",nil,orm.Col("Order.Select")).Where(orm.Gt(orm.Col("Order.ID"),orm.Value(1)))
	q:=orm.Select[int](db,"Result",func(n *int)[]any{return []any{n}},orm.Col("Result.Value")).
		WithCTE("Result",sub,"Value").OrderBy(orm.Col("Result.Value"),false).QuoteIdentifiers(orm.SQLite)
	if rows,err:=q.All(ctx);err!=nil||!reflect.DeepEqual(rows,[]int{7,9}){t.Fatal(rows,err)}
	page,err:=q.Paginate(ctx,orm.SQLite,orm.PageRequest{Page:2,Limit:1})
	if err!=nil||page.Paging.TotalCount!=2||!reflect.DeepEqual(page.Items,[]int{9}){t.Fatal(page,err)}
}
