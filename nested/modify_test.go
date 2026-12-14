package nested_test
import("reflect";"testing";"github.com/gabrielsouto/vereda/nested")
func TestModify(t *testing.T){
 original:=map[string]any{"rows":[]any{map[string]any{"id":1,"value":nil},map[string]any{"id":2}},"empty":[]any{}}
 flat,err:=nested.Flatten(original)
 if err!=nil||!reflect.DeepEqual(flat,map[string]any{"rows.0.id":1,"rows.0.value":nil,"rows.1.id":2,"empty":[]any{}}){t.Fatal(flat,err)}
 updated,found,err:=nested.Remove(original,"rows.0")
 if err!=nil||!found{t.Fatal(found,err)}
 if id,ok:=nested.Get(updated,"rows.0.id");!ok||id!=2{t.Fatal(id,ok)}
 if id,_:=nested.Get(original,"rows.0.id");id!=1{t.Fatal("mutation")}
 if _,found,err:=nested.Remove(updated,"rows.1");err!=nil||found{t.Fatal(found,err)}
 if _,err:=nested.Flatten(map[string]any{"a.b":1});err==nil{t.Fatal("ambiguous")}
}
