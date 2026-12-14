package web

import (
 "net/http"
 "net/url"
)

// RedirectRoute registers a local redirect to another named route. The
// mapper explicitly selects destination parameters; query values are not
// forwarded by default. It uses the same URL generator as ordinary links.
func(r *Router) RedirectRoute(name,pattern string,options RouteOptions,target string,status int,mapper func(*http.Request)RouteURL){
 if !redirectStatus(status)||target==""||target==name{panic("web: configuração de redirect inválida")}
 r.HandleRoute(name,pattern,options,http.HandlerFunc(func(w http.ResponseWriter,req *http.Request){
  var to RouteURL
  if mapper!=nil{to=mapper(req)}
  // Keep all redirects origin-local, regardless of mapper settings.
  to.Scheme,to.Host="",""
  location,err:=r.URLForName(target,to)
  if err!=nil{http.NotFound(w,req);return}
  if err=RedirectLocal(w,req,location,status);err!=nil{http.NotFound(w,req)}
 }))
}

// RouteDefaults returns a copied map with defaults for missing path values.
// Defaults apply to URL generation, not to matching or explicit empty values.
func RouteDefaults(params,defaults map[string]string) map[string]string{
 result:=make(map[string]string,len(params)+len(defaults))
 for key,value:=range defaults{result[key]=value}
 for key,value:=range params{result[key]=value}
 return result
}

// KeepQuery copies only explicitly allowed query keys for redirect mappers.
func KeepQuery(query url.Values,keys ...string)url.Values{
 result:=url.Values{}
 for _,key:=range keys{if values,ok:=query[key];ok{result[key]=append([]string(nil),values...)}}
 return result
}
