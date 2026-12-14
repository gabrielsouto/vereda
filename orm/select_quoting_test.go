package orm

import (
	"database/sql"
	"reflect"
	"testing"
)

func TestSelectQuoteIdentifiers(t *testing.T) {
	sub:=Select[int](nil,"Order",nil,Col("Order.Select")).Where(Gt(Col("Order.ID"),Value(1)))
	base:=Select[int](nil,"Result",nil,Col("Result.Value").As("From")).WithCTE("Result",sub,"Value").OrderBy(Col("Result.Value"),false)
	for _,tc:=range []struct{
		d Dialect
		left,right string
	}{{SQLite,"\"","\""}, {PostgreSQL,"\"","\""}, {MySQL,"`","`"}, {SQLServer,"[","]"}} {
		quote:=func(s string)string{return tc.left+s+tc.right}
		want:="WITH "+quote("Result")+" ("+quote("Value")+") AS (SELECT "+quote("Order")+"."+quote("Select")+" FROM "+quote("Order")+" WHERE "+quote("Order")+"."+quote("ID")+" > @qb0) SELECT "+quote("Result")+"."+quote("Value")+" AS "+quote("From")+" FROM "+quote("Result")+" ORDER BY "+quote("Result")+"."+quote("Value")+" ASC"
		s,args,err:=base.QuoteIdentifiers(tc.d).Build()
		if err!=nil||s!=want||!reflect.DeepEqual(args,[]any{sql.Named("qb0",1)}){t.Fatal(s,args,err,want)}
	}
	if s,_,err:=base.Build();err!=nil||s!="WITH Result (Value) AS (SELECT Order.Select FROM Order WHERE Order.ID > @qb0) SELECT Result.Value AS From FROM Result ORDER BY Result.Value ASC"{t.Fatal(s,err)}
	for _,q:=range []SelectQuery[int]{
		base.QuoteIdentifiers(Dialect{}),
		Select[int](nil,"x; DROP TABLE x",nil,Col("id")).QuoteIdentifiers(PostgreSQL),
		Select[int](nil,"x",nil,Col("x.*")).QuoteIdentifiers(MySQL),
	} {
		if s,args,err:=q.Build();err==nil||s!=""||args!=nil{t.Fatal(s,args,err)}
	}
}
