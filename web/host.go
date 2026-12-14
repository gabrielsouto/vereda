package web

import (
 "net/http"
 "net/url"
 "strings"
)

// AllowedHosts validates the request authority before routing. Names without
// a port match that hostname on any port; entries with a port match exactly.
// No wildcard or forwarding headers are accepted. Configure the edge proxy
// to preserve a validated Host when running behind one.
func AllowedHosts(hosts ...string)func(http.Handler)http.Handler{
 names:=map[string]bool{}
 authorities:=map[string]bool{}
 for _,host:=range hosts{
  if !validRouteAuthority(host)||strings.TrimSpace(host)!=host{panic("web: host permitido inválido")}
  u,_:=url.Parse("http://"+host)
  if u.Port()!=""{authorities[strings.ToLower(u.Host)]=true}else{names[strings.ToLower(u.Hostname())]=true}
 }
 if len(names)+len(authorities)==0{panic("web: informe hosts permitidos")}
 return func(next http.Handler)http.Handler{
  return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
   if validRouteAuthority(r.Host)&&strings.TrimSpace(r.Host)==r.Host{
    u,_:=url.Parse("http://"+r.Host)
    if names[strings.ToLower(u.Hostname())]||authorities[strings.ToLower(u.Host)]{
     next.ServeHTTP(w,r);return
    }
   }
   http.Error(w,"Host inválido",http.StatusBadRequest)
  })
 }
}
