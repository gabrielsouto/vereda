package container

import (
 "fmt"
 "reflect"
 "slices"
 "sort"
 "strings"
)

// Tag marks a primary service for ordered typed discovery. Registration is
// a bootstrap operation; aliases resolve to their tagged primary service.
func Tag[T any](r *Registry,key Key[T],tags ...string)error{
 name:=string(key)
 d,ok:=r.definitions[name]
 if !ok{return fmt.Errorf("%w: %q",ErrMissing,key)}
 if d.typ!=reflect.TypeFor[T](){return fmt.Errorf("%w: %q",ErrType,key)}
 if d.alias!=""{return fmt.Errorf("container: marque o destino principal de %q",key)}
 for _,tag:=range tags{
  if strings.TrimSpace(tag)==""||strings.TrimSpace(tag)!=tag{return fmt.Errorf("container: tag inválida")}
 }
 d.tags=append(slices.Clone(d.tags),tags...)
 slices.Sort(d.tags)
 d.tags=slices.Compact(d.tags)
 r.definitions[name]=d
 return nil
}

type ServiceInfo struct {
 Name string
 Type reflect.Type
 Lifetime Lifetime
 Tags []string
}

// Services returns metadata without constructing services; aliases are
// included as names, with the effective lifetime and tags of the target.
func(c *Container)Services()[]ServiceInfo{
 result:=make([]ServiceInfo,0,len(c.providers))
 for name,p:=range c.providers{
  result=append(result,ServiceInfo{name,p.typ,p.lifetime,slices.Clone(p.tags)})
 }
 sort.Slice(result,func(i,j int)bool{return result[i].Name<result[j].Name})
 return result
}

// Tagged resolves all primary services with a tag in registration-name
// order. Check types before constructing any service. An error discards
// the result but does not undo factories that already ran.
func Tagged[T any](scope *Scope,tag string)([]T,error){
 if scope==nil||scope.app==nil{return nil,fmt.Errorf("container: resolução exige um escopo")}
 names:=scope.app.tags[tag]
 for _,name:=range names{
  if scope.app.providers[name].typ!=reflect.TypeFor[T](){return nil,fmt.Errorf("%w: %q",ErrType,name)}
 }
 result:=make([]T,0,len(names))
 for _,name:=range names{
  v,err:=Resolve(scope,Key[T](name))
  if err!=nil{return nil,err}
  result=append(result,v)
 }
 return result,nil
}
