package migrations_test

import(
 "context"
 "database/sql"
 "errors"
 "reflect"
 "testing"
 "time"
 "github.com/gabrielsouto/vereda/orm"
)

func TestORMBatchAndNamedFinders(t *testing.T){
 ctx,db:=t.Context(),openSQLite(t)
 if _,err:=db.ExecContext(ctx,"CREATE TABLE items (id INTEGER PRIMARY KEY,name TEXT UNIQUE, modified TEXT)");err!=nil{t.Fatal(err)}
 type item struct{ID int64;Name string}
 table:=orm.Table[item]{DB:db,Projection:orm.Projection[item]{Name:"items",Columns:[]string{"id","name"},Targets:func(v *item)[]any{return []any{&v.ID,&v.Name}}}}
 table.Finders=map[string]orm.Finder[item]{"ordered":func(q orm.Query[item])orm.Query[item]{return q.OrderByID()}}
 committed:=0
 plan:=orm.SavePlan[item]{Save:func(ctx context.Context,tx orm.Queryer,v *item)error{
  _,err:=tx.ExecContext(ctx,"INSERT INTO items(id,name) VALUES (?,?)",v.ID,v.Name);return err
 },AfterCommit:func(context.Context,item){committed++}}
 if got,err:=table.SaveMany(ctx,[]item{{1,"a"},{2,"a"}},plan);err==nil||got!=nil||committed!=0{t.Fatal(got,err,committed)}
 var n int
 if err:=db.QueryRowContext(ctx,"SELECT count(*) FROM items").Scan(&n);err!=nil||n!=0{t.Fatal(n,err)}
 if got,err:=table.SaveMany(ctx,[]item{{1,"a"},{2,"b"}},plan);err!=nil||len(got)!=2||committed!=2{t.Fatal(got,err,committed)}
 q,err:=table.FindNamed("ordered");if err!=nil{t.Fatal(err)}
 if got,err:=q.All(ctx);err!=nil||!reflect.DeepEqual(got,[]item{{1,"a"},{2,"b"}}){t.Fatal(got,err)}
 if _,err:=table.FindNamed("missing");err==nil{t.Fatal("finder")}
 if got:=table.FinderNames();!reflect.DeepEqual(got,[]string{"all","ordered"}){t.Fatal(got)}
 table.Timestamp=&orm.Timestamp{Now:func()time.Time{return time.Date(2024,1,1,12,0,0,0,time.UTC)}}
 if n,err:=table.TouchAll(ctx,orm.Gte(orm.Col("id"),orm.Value(1)),orm.TimestampUpdate);err!=nil||n!=2{t.Fatal(n,err)}
 if n,err:=table.DeleteManyByKey(ctx,orm.Key{1},orm.Key{2});err!=nil||n!=2{t.Fatal(n,err)}
}

func TestAppendCollectionSQLite(t *testing.T){
 ctx,db:=t.Context(),openSQLite(t)
 if _,err:=db.ExecContext(ctx,"CREATE TABLE children (id INTEGER PRIMARY KEY,name TEXT)");err!=nil{t.Fatal(err)}
 if _,err:=db.ExecContext(ctx,"INSERT INTO children VALUES(1,'old'),(2,'keep')");err!=nil{t.Fatal(err)}
 type item struct{ID int;Name string}
 plan:=orm.CollectionPlan[item,item,int]{
  Current:func(ctx context.Context,q orm.Queryer)([]item,error){
   rows,err:=q.QueryContext(ctx,"SELECT id,name FROM children ORDER BY id")
   if err!=nil{return nil,err};defer rows.Close()
   var result []item
   for rows.Next(){var v item;if err:=rows.Scan(&v.ID,&v.Name);err!=nil{return nil,err};result=append(result,v)}
   return result,rows.Err()
  },
  InputKey:func(i item)int{return i.ID},CurrentKey:func(i item)int{return i.ID},
  Save:func(ctx context.Context,q orm.Queryer,v item,previous *item)error{
   if previous!=nil{_,err:=q.ExecContext(ctx,"UPDATE children SET name=? WHERE id=?",v.Name,v.ID);return err}
   _,err:=q.ExecContext(ctx,"INSERT INTO children VALUES(?,?)",v.ID,v.Name);return err
  },
 }
 if err:=orm.AppendCollection(ctx,db,[]item{{3,"new"}},plan);!errors.Is(err,orm.ErrTransactionRequired){t.Fatal(err)}
 if err:=orm.Transaction(ctx,db,func(tx orm.Queryer)error{return orm.AppendCollection(ctx,tx,[]item{{1,"updated"},{3,"new"}},plan)});err!=nil{t.Fatal(err)}
 var count int
 if err:=db.QueryRowContext(ctx,"SELECT count(*) FROM children").Scan(&count);err!=nil||count!=3{t.Fatal(count,err)}
 var name sql.NullString
 if err:=db.QueryRowContext(ctx,"SELECT name FROM children WHERE id=1").Scan(&name);err!=nil||name.String!="updated"{t.Fatal(name,err)}
}
