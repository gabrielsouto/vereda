package orm

import (
	"database/sql"
	"reflect"
	"testing"
)

func TestSetOperations(t *testing.T) {
	base:=Select[int](nil,"left_set",nil,Col("value")).Where(Gt(Col("value"),Value(1)))
	right:=Select[int](nil,"right_set",nil,Col("value")).Where(Lt(Col("value"),Value(5)))
	for _,tc:=range []struct{q SelectQuery[int];op string}{
		{base.Intersect(right),"INTERSECT"},
		{base.Except(right),"EXCEPT"},
		{base.IntersectAll(right).ForDialect(PostgreSQL),"INTERSECT ALL"},
		{base.ExceptAll(right).ForDialect(MySQL),"EXCEPT ALL"},
	}{
		s,args,err:=tc.q.Build()
		want:="SELECT value FROM left_set WHERE value > @qb0 "+tc.op+" SELECT value FROM right_set WHERE value < @qb1"
		if err!=nil||s!=want||!reflect.DeepEqual(args,[]any{sql.Named("qb0",1),sql.Named("qb1",5)}){t.Fatal(s,args,err,want)}
	}
	q:=base.Union(right).Intersect(base)
	s,_,err:=q.Build()
	want:="SELECT * FROM (SELECT value FROM left_set WHERE value > @qb0 UNION SELECT value FROM right_set WHERE value < @qb1) AS vereda_set_left INTERSECT SELECT value FROM left_set WHERE value > @qb2"
	if err!=nil||s!=want{t.Fatal(s,err)}
	for _,dialect:=range []Dialect{SQLite,SQLServer,{}}{
		if s,args,err:=base.ExceptAll(right).ForDialect(dialect).Build();err==nil||s!=""||args!=nil{t.Fatal(s,args,err)}
	}
	if _,_,err:=base.IntersectAll(right).Build();err==nil{t.Fatal("dialect not declared")}
	if _,_,err:=base.Intersect(Select[int](nil,"two",nil,Col("x"),Col("y"))).Build();err==nil{t.Fatal("arity mismatch")}
	if _,_,err:=base.Except(right.OrderBy(Col("value"),false)).Build();err==nil{t.Fatal("ordered right operand")}
}
