package collection_test

import (
	"cmp"
	"errors"
	"iter"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/collection"
)

func assertCollected[T any](t *testing.T, source iter.Seq2[T,error], want []T) {
	t.Helper()
	got,err := collection.Collect(source)
	if err!=nil || !reflect.DeepEqual(got,want) { t.Fatalf("coleção: %#v, erro %v; esperava %#v",got,err,want) }
}
func TestSequences(t *testing.T) {
	source := collection.FromSlice([]int{3,1,2,1,4,5})
	assertCollected(t,collection.Filter(source,func(x int) bool {return x%2!=0}),[]int{3,1,1,5})
	assertCollected(t,collection.Reject(source,func(x int) bool {return x%2!=0}),[]int{2,4})
	assertCollected(t,collection.Unique(collection.Skip(source,1)),[]int{1,2,4,5})
	assertCollected(t,collection.Chunk(source,4),[][]int{{3,1,2,1},{4,5}})
	assertCollected(t,collection.Window(source,3,2),[][]int{{3,1,2},{2,1,4}})
	assertCollected(t,collection.Window(source,2,3),[][]int{{3,1},{1,4}})
	assertCollected(t,collection.Append(collection.Take(source,1),collection.FromSlice([]int{7})),[]int{3,7})
	assertCollected(t,collection.FlatMap(collection.FromSlice([][]int{{1,2},{},{3}}),collection.FromSlice[int]),[]int{1,2,3})
	assertCollected(t,collection.SortBy(source,cmp.Compare[int]),[]int{1,1,2,3,4,5})
	type row struct { Name string; Score int }
	rows:=collection.FromSlice([]row{{"a",2},{"b",1},{"c",2}})
	assertCollected(t,collection.SortBy(rows,func(a,b row)int{return cmp.Compare(a.Score,b.Score)}),[]row{{"b",1},{"a",2},{"c",2}})
}
func TestCollectionLazinessAndErrors(t *testing.T) {
	broken:=errors.New("origem")
	reads:=0
	source:=func(yield func(int,error)bool) {
		for _,x:=range []int{1,2,3} { reads++; if !yield(x,nil){return} }
		reads++;yield(0,broken)
	}
	assertCollected(t,collection.Take(collection.Filter(source,func(n int)bool{return n%2==0}),1),[]int{2})
	if reads!=2 {t.Fatal(reads)}
	for _,s:=range []iter.Seq2[int,error]{
		collection.Skip(source,10),collection.Unique(source),collection.Reject(source,func(int)bool{return true}),collection.SortBy(source,cmp.Compare[int]),
	} {
		if got,err:=collection.Collect(s);got!=nil || !errors.Is(err,broken){t.Fatalf("%v %v",got,err)}
	}
	if got,err:=collection.Collect(collection.Chunk(source,5));got!=nil || !errors.Is(err,broken){t.Fatalf("%v %v",got,err)}
	if got,err:=collection.Collect(collection.Window(source,5,1));got!=nil || !errors.Is(err,broken){t.Fatalf("%v %v",got,err)}
	reads=0
	if _,err:=collection.Collect(collection.Chunk(source,0));err==nil || reads!=0 {t.Fatalf("chunk inválido %v %d",err,reads)}
	if _,err:=collection.Collect(collection.Window(source,2,0));err==nil || reads!=0 {t.Fatalf("window inválido %v %d",err,reads)}
	if _,err:=collection.Materialize(source);!errors.Is(err,broken){t.Fatal(err)}
	reads=0
	replay,err:=collection.Materialize(collection.Take(source,3))
	if err!=nil {t.Fatal(err)}
	assertCollected(t,replay,[]int{1,2,3})
	assertCollected(t,replay,[]int{1,2,3})
	if reads!=3 {t.Fatal(reads)}
}
func TestAggregates(t *testing.T) {
	source:=collection.FromSlice([]int{3,1,2,1,4,5})
	key:=func(x int)int{return x}
	if v,ok,e:=collection.First(source);v!=3||!ok||e!=nil{t.Fatal(v,ok,e)}
	if v,ok,e:=collection.Last(source);v!=5||!ok||e!=nil{t.Fatal(v,ok,e)}
	if v,e:=collection.Contains(source,4);!v||e!=nil{t.Fatal(v,e)}
	if v,e:=collection.Any(source,func(x int)bool{return x>10});v||e!=nil{t.Fatal(v,e)}
	if v,e:=collection.Every(source,func(x int)bool{return x>0});!v||e!=nil{t.Fatal(v,e)}
	if v,e:=collection.Count(source);v!=6||e!=nil{t.Fatal(v,e)}
	if v,e:=collection.CountBy(source,key);!reflect.DeepEqual(v,map[int]int{1:2,2:1,3:1,4:1,5:1})||e!=nil{t.Fatal(v,e)}
	if v,e:=collection.SumOf(source,key);v!=16||e!=nil{t.Fatal(v,e)}
	if v,ok,e:=collection.AvgOf(source,key);v!=16.0/6||!ok||e!=nil{t.Fatal(v,ok,e)}
	if v,ok,e:=collection.MedianOf(source,key);v!=2.5||!ok||e!=nil{t.Fatal(v,ok,e)}
	if v,ok,e:=collection.MinBy(source,key);v!=1||!ok||e!=nil{t.Fatal(v,ok,e)}
	if v,ok,e:=collection.MaxBy(source,key);v!=5||!ok||e!=nil{t.Fatal(v,ok,e)}
	empty:=collection.FromSlice([]int{})
	if _,ok,e:=collection.AvgOf(empty,key);ok||e!=nil{t.Fatal(ok,e)}
	if _,ok,e:=collection.MedianOf(empty,key);ok||e!=nil{t.Fatal(ok,e)}
	if v,e:=collection.Every(empty,func(int)bool{return false});!v||e!=nil{t.Fatal(v,e)}
	if v,e:=collection.Any(empty,func(int)bool{return true});v||e!=nil{t.Fatal(v,e)}
}
