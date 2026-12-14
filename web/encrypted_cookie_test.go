package web
import("bytes";"encoding/base64";"encoding/json";"net/http";"net/http/httptest";"strings";"testing";"time";"github.com/gabrielsouto/vereda/view")

func TestEncryptedCookieRoundTrip(t *testing.T){
 c:=EncryptedCookie[string]{Name:"private",Key:bytes.Repeat([]byte{42},32),Secure:true,Cookie:SessionCookieOptions{Path:"/app",SameSite:http.SameSiteStrictMode}}
 issue:=func()*http.Cookie{
  t.Helper();w:=httptest.NewRecorder()
  if err:=c.Write(w,"confidential");err!=nil{t.Fatal(err)}
  return w.Result().Cookies()[0]
 }
 cookie,second:=issue(),issue()
 if cookie.Value==second.Value||!cookie.Secure||!cookie.HttpOnly||cookie.Path!="/app"{t.Fatal(cookie)}
 read:=func(c EncryptedCookie[string],cookie *http.Cookie)(string,bool){
  req:=httptest.NewRequest("GET","https://example.test/app",nil);req.AddCookie(cookie);return c.Read(req)
 }
 if v,ok:=read(c,cookie);!ok||v!="confidential"{t.Fatal(v,ok)}
 raw,err:=base64.RawURLEncoding.DecodeString(cookie.Value)
 if err!=nil||bytes.Contains(raw,[]byte("confidential")){t.Fatal(err)}
 raw[len(raw)-1]^=1
 altered:=*cookie;altered.Value=base64.RawURLEncoding.EncodeToString(raw)
 if _,ok:=read(c,&altered);ok{t.Fatal("tampering")}
 other:=c;other.Name="another";renamed:=*cookie;renamed.Name="another"
 if _,ok:=read(other,&renamed);ok{t.Fatal("cross-cookie replay")}
 wrong:=c;wrong.Key=bytes.Repeat([]byte{1},32)
 if _,ok:=read(wrong,cookie);ok{t.Fatal("wrong key")}
 aead,_,err:=c.setup();if err!=nil{t.Fatal(err)}
 past,_:=json.Marshal(encryptedPayload[string]{Issued:time.Now().Add(-9*time.Hour).Unix(),Value:"old"})
 old:=*cookie;old.Value=base64.RawURLEncoding.EncodeToString(aead.Seal(nil,nil,past,[]byte("vereda-cookie-v1:"+c.Name)))
 if _,ok:=read(c,&old);ok{t.Fatal("expired")}
 if err:=c.Write(httptest.NewRecorder(),strings.Repeat("x",4096));err==nil{t.Fatal("size")}
 w:=httptest.NewRecorder();if err:=c.Clear(w);err!=nil||w.Result().Cookies()[0].MaxAge!=-1{t.Fatal(err)}
}
func TestSessionCSRF(t *testing.T){
 store:=&MemorySessionStore[string]{}
 c:=SessionCSRF{Session:ServerSession[string]{Name:"csrf_session",Store:store}}
 h:=c.Middleware(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Write([]byte(view.CSRFToken(r.Context())))}))
 call:=func(method,path,token string,cookie *http.Cookie)*httptest.ResponseRecorder{
  r:=httptest.NewRequest(method,path,nil)
  if cookie!=nil{r.AddCookie(cookie)}
  if token!=""{r.Header.Set("X-CSRF-Token",token)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 initial:=call("GET","/","",nil)
 token:=initial.Body.String();cookie:=initial.Result().Cookies()[0]
 if token==""||token==cookie.Value||initial.Header().Get("Cache-Control")!="private, no-store"{t.Fatal(initial)}
 if got:=call("POST","/",token,cookie);got.Code!=200{t.Fatal(got.Code)}
 for _,bad:=range []*httptest.ResponseRecorder{call("POST","/",token,nil),call("POST","/","wrong",cookie),call("POST","/?_csrfToken="+token,"",cookie)}{if bad.Code!=403{t.Fatal(bad.Code)}}
 if err:=store.Delete(t.Context(),cookie.Value);err!=nil{t.Fatal(err)}
 if got:=call("POST","/",token,cookie);got.Code!=403{t.Fatal(got.Code)}
}
