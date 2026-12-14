package nested

import (
 "fmt"
 "maps"
 "slices"
 "strings"
)

// Remove deletes a literal path without mutating the input. Deleting a list
// element compacts that list; missing paths leave the original unchanged.
func Remove(document any,path string)(any,bool,error){
 parts,err:=pathParts(path)
 if err!=nil{return nil,false,err}
 for _,p:=range parts{if p=="{n}"||p=="{s}"{return nil,false,fmt.Errorf("nested: remoção exige caminho literal")}}
 result,found:=remove(document,parts)
 return result,found,nil
}
func remove(document any,parts []string)(any,bool){
 key:=parts[0]
 next,found:=child(document,key)
 if !found{return document,false}
 if len(parts)==1{
  switch value:=document.(type){
  case map[string]any:
   copy:=maps.Clone(value);delete(copy,key);return copy,true
  case []any:
   i,_:=index(key,len(value));copy:=slices.Clone(value);return slices.Delete(copy,i,i+1),true
  }
 }
 updated,found:=remove(next,parts[1:])
 if !found{return document,false}
 switch value:=document.(type){
 case map[string]any:
  copy:=maps.Clone(value);copy[key]=updated;return copy,true
 case []any:
  i,_:=index(key,len(value));copy:=slices.Clone(value);copy[i]=updated;return copy,true
 }
 return document,false
}

// Flatten converts object/list paths to a map. Empty containers and nil
// values are leaves. Reject ambiguous object keys rather than lose data.
func Flatten(document any)(map[string]any,error){
 result:=map[string]any{}
 var walk func(any,string)error
 walk=func(v any,prefix string)error{
  path:=func(k string)string{if prefix==""{return k};return prefix+"."+k}
  switch value:=v.(type){
  case map[string]any:
   if len(value)>0{
    for k,item:=range value{
     if k==""||strings.Contains(k,".")||k=="{n}"||k=="{s}"{return fmt.Errorf("nested: chave ambígua %q",k)}
     if err:=walk(item,path(k));err!=nil{return err}
    }
    return nil
   }
  case []any:
   if len(value)>0{
    for i,item:=range value{if err:=walk(item,path(fmt.Sprint(i)));err!=nil{return err}}
    return nil
   }
  }
  result[prefix]=v
  return nil
 }
 if err:=walk(document,"");err!=nil{return nil,err}
 return result,nil
}
