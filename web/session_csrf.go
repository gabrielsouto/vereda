package web

import(
 "crypto/rand"
 "crypto/subtle"
 "net/http"

 "github.com/gabrielsouto/vereda/view"
)

// SessionCSRF uses a dedicated server-side session for the token. Its
// cookie carries only a random session identifier, not the token itself.
// Use a separate cookie name and store namespace from the login session.
type SessionCSRF struct {
 Session ServerSession[string]
 Skip func(*http.Request)bool
 HeaderOnly bool
}
func(c SessionCSRF)Middleware(next http.Handler)http.Handler{
 if c.Session.Store==nil||c.Session.ValidateCookie()!=nil{panic("web: sessão CSRF inválida")}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  token,found,err:=c.Session.Read(r)
  if err!=nil{reportHTTPError(w,500,err);http.Error(w,"Erro interno",500);return}
  safe:=r.Method==http.MethodGet||r.Method==http.MethodHead||r.Method==http.MethodOptions
  if safe&&(!found||token==""){
   token=rand.Text()
   if err=c.Session.Write(w,r,token);err!=nil{reportHTTPError(w,500,err);http.Error(w,"Erro interno",500);return}
  }
  if !safe&&(c.Skip==nil||!c.Skip(r)){
   if !found||token==""{http.Error(w,"Token do formulário inválido",403);return}
   sent:=r.Header.Get("X-CSRF-Token")
   if sent==""&&!c.HeaderOnly{
    previouslyParsed:=r.MultipartForm!=nil
    sent,err=submittedToken(w,r)
    if !previouslyParsed&&r.MultipartForm!=nil{defer r.MultipartForm.RemoveAll()}
    if err!=nil{http.Error(w,"Formulário inválido",400);return}
   }
   if subtle.ConstantTimeCompare([]byte(sent),[]byte(token))!=1{http.Error(w,"Token do formulário inválido",403);return}
  }
  if safe{w.Header().Set("Cache-Control","private, no-store")}
  next.ServeHTTP(w,r.WithContext(view.WithCSRF(r.Context(),token)))
 })
}
