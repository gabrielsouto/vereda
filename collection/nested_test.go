package collection_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/collection"
)

type treeRow struct {
	ID, Parent int
}

func treeKey(v treeRow) int { return v.ID }
func treeParent(v treeRow) (int, bool) { return v.Parent, v.Parent != 0 }

func TestNestedAndTail(t *testing.T) {
	input := []treeRow{{3,1},{1,0},{2,1},{4,3},{5,99}}
	forest, err := collection.Nest(collection.FromSlice(input), treeKey, treeParent)
	if err != nil { t.Fatal(err) }
	for order, want := range map[collection.Traversal][]treeRow{
		collection.PreOrder: {{1,0},{3,1},{4,3},{2,1},{5,99}},
		collection.PostOrder: {{4,3},{3,1},{2,1},{1,0},{5,99}},
		collection.Leaves: {{4,3},{2,1},{5,99}},
	} {
		assertCollected(t, collection.ListNested(forest,order), want)
	}
	assertCollected(t, collection.Take(collection.ListNested(forest,collection.PreOrder),1), []treeRow{{1,0}})
	for _, bad := range [][]treeRow{{{1,0},{1,0}},{{1,2},{2,1}},{{1,1}}} {
		if got,err:=collection.Nest(collection.FromSlice(bad),treeKey,treeParent);got!=nil||err==nil{t.Fatal(got,err)}
	}
	values := collection.FromSlice([]int{1,2,3,4,5})
	assertCollected(t,collection.TakeLast(values,2),[]int{4,5})
	assertCollected(t,collection.TakeLast(values,8),[]int{1,2,3,4,5})
	assertCollected(t,collection.TakeLast(collection.FromSlice([]int{}),1),[]int{})
	assertCollected(t,collection.StopWhen(values,func(n int)bool{return n==3}),[]int{1,2})
	if v,ok,err:=collection.FirstMatch(values,func(n int)bool{return n>2});v!=3||!ok||err!=nil{t.Fatal(v,ok,err)}
	if _,ok,err:=collection.FirstMatch(values,func(n int)bool{return false});ok||err!=nil{t.Fatal(ok,err)}
	if got,err:=collection.Transpose(collection.FromSlice([][]int{{1,2},{3,4}}));err!=nil||!reflect.DeepEqual(got,[][]int{{1,3},{2,4}}){t.Fatal(got,err)}
	if got,err:=collection.Transpose(collection.FromSlice([][]int{{1},{2,3}}));err==nil||got!=nil{t.Fatal(got,err)}
	broken:=errors.New("broken")
	reads:=0
	failing:=func(yield func(int,error)bool){reads++;if yield(1,nil){reads++;yield(0,broken)}}
	if _,err:=collection.Collect(collection.TakeLast(failing,0));err==nil||reads!=0{t.Fatal(err,reads)}
	if got,err:=collection.Collect(collection.TakeLast(failing,1));got!=nil||!errors.Is(err,broken){t.Fatal(got,err)}
	assertCollected(t,collection.StopWhen(failing,func(n int)bool{return n==1}),[]int{})
}
