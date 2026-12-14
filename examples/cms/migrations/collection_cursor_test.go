package migrations_test

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/collection"
	"github.com/gabrielsouto/vereda/orm"
)

func TestCollectionFromQueryCursor(t *testing.T) {
	db:=openSQLite(t)
	ctx,cancel:=context.WithTimeout(t.Context(),5*time.Second)
	defer cancel()
	for _,stmt:=range []string{"CREATE TABLE scores(id INTEGER PRIMARY KEY, team TEXT, score INTEGER)", "INSERT INTO scores VALUES (1,'red',2),(2,'blue',1),(3,'red',2),(4,'blue',4)"}{
		if _,err:=db.ExecContext(ctx,stmt);err!=nil{t.Fatal(err)}
	}
	type row struct{ID int64;Team string;Score int}
	table:=orm.Table[row]{DB:db,Projection:orm.Projection[row]{Name:"scores",Columns:[]string{"id","team","score"},Targets:func(v *row)[]any{return []any{&v.ID,&v.Team,&v.Score}}}}
	query:=table.Find().OrderByID()
	team:=func(v row)string{return v.Team}
	got,err:=collection.Collect(collection.Take(collection.Filter(query.Iter(ctx),func(v row)bool{return v.Team=="red"}),1))
	if err!=nil||!reflect.DeepEqual(got,[]row{{1,"red",2}}){t.Fatal(got,err)}
	// Single pooled connection must be released by early termination.
	var count int
	if err:=db.QueryRowContext(ctx,"SELECT COUNT(*) FROM scores").Scan(&count);err!=nil||count!=4{t.Fatal(count,err)}
	replay,err:=collection.Materialize(query.Iter(ctx))
	if err!=nil{t.Fatal(err)}
	groups,err:=collection.CountBy(replay,team)
	if err!=nil||!reflect.DeepEqual(groups,map[string]int{"red":2,"blue":2}){t.Fatal(groups,err)}
	avg,ok,err:=collection.AvgOf(replay,func(v row)int{return v.Score})
	if err!=nil||!ok||avg!=2.25{t.Fatal(avg,ok,err)}
	bad:=orm.Table[int]{DB:db,Projection:orm.Projection[int]{Name:"scores",Columns:[]string{"team"},Targets:func(v *int)[]any{return []any{v}}}}
	if got,err:=collection.Collect(bad.Find().Iter(ctx));got!=nil||err==nil{t.Fatal(got,err)}
	var check sql.NullInt64
	if err:=db.QueryRowContext(ctx,"SELECT 1").Scan(&check);err!=nil||!check.Valid{t.Fatal(check,err)}
}
