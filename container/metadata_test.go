package container

import (
 "context"
 "errors"
 "reflect"
 "testing"
)

func TestTransientTagsAndIntrospection(t *testing.T){
 var r Registry
 calls:=0
 factory:=func(context.Context)(int,error){calls++;return calls,nil}
 must(t,Register(&r,Key[int]("b"),Transient,factory))
 must(t,Register(&r,Key[int]("a"),Shared,factory))
 must(t,Alias(&r,Key[int]("alias"),Key[int]("a")))
 must(t,Tag(&r,Key[int]("b"),"workers","workers"))
 must(t,Tag(&r,Key[int]("a"),"workers"))
 app,err:=r.Build(t.Context());must(t,err)
 info:=app.Services()
 if calls!=0||len(info)!=3||info[0].Name!="a"||info[1].Name!="alias"||info[2].Lifetime!=Transient{t.Fatal(info,calls)}
 info[0].Tags[0]="mutated"
 if app.Services()[0].Tags[0]!="workers"{t.Fatal("metadata aliases registry")}
 scope:=app.Scope(t.Context())
 for i,want:=range [][]int{{1,2},{1,3}}{
  got,err:=Tagged[int](scope,"workers")
  if err!=nil||!reflect.DeepEqual(got,want){t.Fatal(i,got,err)}
 }
 if _,err:=Tagged[string](scope,"workers");!errors.Is(err,ErrType)||calls!=3{t.Fatal(err,calls)}
 must(t,Replace(&r,Key[int]("b"),Transient,func(context.Context)(int,error){return 99,nil}))
 newApp,err:=r.Build(t.Context());must(t,err)
 got,err:=Tagged[int](newApp.Scope(t.Context()),"workers")
 if err!=nil||got[1]!=99{t.Fatal(got,err)}
}
