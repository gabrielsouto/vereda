package orm

import (
 "fmt"
 "slices"
 "maps"
)

func(t Table[T])FindNamed(name string)(Query[T],error){
 if name=="all"{return t.Find(),nil}
 finder,ok:=t.Finders[name]
 if !ok||finder==nil{return Query[T]{},fmt.Errorf("orm: finder desconhecido %q",name)}
 return finder(t.Find()),nil
}
func(t Table[T])FinderNames()[]string{
 names:=[]string{"all"}
 for _,name:=range slices.Sorted(maps.Keys(t.Finders)){
  if name!="all"&&t.Finders[name]!=nil{names=append(names,name)}
 }
 return names
}
