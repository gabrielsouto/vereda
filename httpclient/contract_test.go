package httpclient

import (
 "compress/gzip"
 "context"
 "encoding/json"
 "io"
 "net/http"
 "net/http/cookiejar"
 "net/http/httptest"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
 "reflect"
 "strings"
 "testing"
 "time"
)

func TestCakeHTTPClientContract(t *testing.T){
 cake:=os.Getenv("VEREDA_CAKE_REFERENCE")
 if cake==""{t.Skip("set VEREDA_CAKE_REFERENCE to locked installation")}
 h:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  write:=func(status int,data any){w.Header().Set("Content-Type","application/json");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(data)}
  switch r.URL.Path{
  case "/echo":
   var value map[string]int
   if r.Method!="GET"{if err:=json.NewDecoder(r.Body).Decode(&value);err!=nil{write(400,nil);return}}
   write(200,map[string]any{"method":r.Method,"header":r.Header.Get("X-Fixture"),"name":r.URL.Query().Get("name"),"value":value})
  case "/form":
   if err:=r.ParseForm();err!=nil{write(400,nil);return};write(200,r.PostForm.Get("name"))
  case "/auth":
   u,p,ok:=r.BasicAuth();write(200,ok&&u=="fixture"&&p=="secret")
  case "/cookie":
   http.SetCookie(w,&http.Cookie{Name:"fixture",Value:"value",Path:"/"});write(200,true)
  case "/cookie-read":
   cookie,err:=r.Cookie("fixture");write(200,err==nil&&cookie.Value=="value")
  case "/redirect":
   w.Header().Set("Location","/echo");w.WriteHeader(302)
  case "/gzip":
   w.Header().Set("Content-Type","application/json");w.Header().Set("Content-Encoding","gzip")
   gz:=gzip.NewWriter(w);_ = json.NewEncoder(gz).Encode(map[string]int{"n":7});_ = gz.Close()
  case "/head": w.WriteHeader(204)
  case "/missing":write(404,"missing")
  case "/multipart":
   if err:=r.ParseMultipartForm(1024);err!=nil{write(400,nil);return};defer r.MultipartForm.RemoveAll()
   f,info,err:=r.FormFile("file");if err!=nil{write(400,nil);return};defer f.Close()
   body,err:=io.ReadAll(f);if err!=nil{write(400,nil);return}
   write(200,map[string]string{"file":info.Filename,"body":string(body),"note":r.FormValue("note")})
  default:write(404,nil)
  }
 }))
 defer h.Close()
 path:=filepath.Join(t.TempDir(),"fixture.txt")
 if err:=os.WriteFile(path,[]byte("hello"),0600);err!=nil{t.Fatal(err)}
 fixture,err:=filepath.Abs("../reference/cake-standard/http-client-fixture.php")
 if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithTimeout(t.Context(),45*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,"php",fixture,h.URL,path);cmd.Dir=cake
 raw,err:=cmd.Output()
 if err!=nil{if exit,ok:=err.(*exec.ExitError);ok{t.Log(string(exit.Stderr))};t.Fatal(err)}
 var expected map[string]any
 if err=json.Unmarshal(raw,&expected);err!=nil{t.Fatal(string(raw),err)}
 jar,err:=cookiejar.New(nil);if err!=nil{t.Fatal(err)}
 c:=New(Options{Jar:jar,Timeout:5*time.Second,Headers:http.Header{"X-Fixture":{"test"}}})
 report:=map[string]any{}
 send:=func(name string,req *http.Request,client *Client,decode bool){
  t.Helper()
  result,err:=client.Do(req)
  if err!=nil{t.Fatal(name,err)}
  res:=result.Response
  if !decode{defer res.Body.Close();report[name]=res.StatusCode;return}
  var v any
  if err:=DecodeJSON(res,4096,&v);err!=nil{t.Fatal(name,err)}
  report[name]=[]any{res.StatusCode,v}
 }
 request:=func(method,path string)*http.Request{t.Helper();req,err:=http.NewRequestWithContext(ctx,method,h.URL+path,nil);if err!=nil{t.Fatal(err)};return req}
 send("get",request("GET","/echo?name="+url.QueryEscape("a & b")),c,true)
 for _,method:=range []string{"POST","PUT","PATCH","DELETE","OPTIONS"}{
  req,err:=JSONRequest(ctx,method,h.URL+"/echo",map[string]int{"n":7});if err!=nil{t.Fatal(err)}
  send(strings.ToLower(method),req,c,true)
 }
 req,err:=FormRequest(ctx,"POST",h.URL+"/form",url.Values{"name":{"a & b"}});if err!=nil{t.Fatal(err)}
 send("form",req,c,true)
 req=request("GET","/auth");req.SetBasicAuth("fixture","secret");send("auth",req,c,true)
 send("cookie",request("GET","/cookie"),c,true);send("cookieRead",request("GET","/cookie-read"),c,true)
 send("redirect",request("GET","/redirect"),c,true)
 stop:=New(Options{CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}})
 send("noRedirect",request("GET","/redirect"),stop,false)
 send("gzip",request("GET","/gzip"),c,true)
 send("head",request("HEAD","/head"),c,false);send("missing",request("GET","/missing"),c,true)
 req,err=MultipartRequest(ctx,"POST",h.URL+"/multipart",url.Values{"note":{"ok"}},[]FilePart{{Field:"file",Filename:"fixture.txt",Data:[]byte("hello")}},4096)
 if err!=nil{t.Fatal(err)};send("multipart",req,c,true)
 data,err:=json.Marshal(report);if err!=nil{t.Fatal(err)}
 var got map[string]any
 if err=json.Unmarshal(data,&got);err!=nil{t.Fatal(err)}
 for key,want:=range expected{if !reflect.DeepEqual(want,got[key]){t.Errorf("%s: CakePHP=%#v Go=%#v",key,want,got[key])}}
 if len(got)!=len(expected){t.Fatal("different number of cases")}
}

func TestProxyAndStream(t *testing.T){
 proxy:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Host!="fixture.invalid"||r.Header.Get("Proxy-Authorization")!="Basic dTpw"{w.WriteHeader(400);return}
  w.Header().Set("Content-Type","text/plain")
  w.Write([]byte("one"));if err:=http.NewResponseController(w).Flush();err!=nil{t.Error(err)}
  w.Write([]byte("two"))
 }))
 defer proxy.Close()
 proxyURL,_:=url.Parse(proxy.URL);proxyURL.User=url.UserPassword("u","p")
 transport:=http.DefaultTransport.(*http.Transport).Clone();transport.Proxy=http.ProxyURL(proxyURL);defer transport.CloseIdleConnections()
 client:=New(Options{Transport:transport})
 req,err:=http.NewRequestWithContext(t.Context(),"GET","http://fixture.invalid/stream",nil);if err!=nil{t.Fatal(err)}
 result,err:=client.Do(req);if err!=nil{t.Fatal(err)}
 defer result.Response.Body.Close()
 first:=make([]byte,3)
 if _,err:=io.ReadFull(result.Response.Body,first);err!=nil||string(first)!="one"||result.Response.StatusCode!=200{t.Fatal(string(first),err,result.Response.StatusCode)}
 rest,err:=io.ReadAll(result.Response.Body);if err!=nil||string(rest)!="two"{t.Fatal(string(rest),err)}
}
