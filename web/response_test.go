package web

import(
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
 "github.com/gabrielsouto/vereda/event"
)
func TestControllerPriorityAndRedirect(t *testing.T){
 var trace []string
 component:=func(name string,priority int)Component{return Component{Priority:priority,BeforeFilter:func(context.Context,*event.Event[*ControllerRequest])error{trace=append(trace,name);return nil}}}
 c:=NewController(component("late",20),component("early",1))
 h:=c.Handle(func(r *ControllerRequest)(Presenter,error){return nil,r.Response.Redirect("/done?ok=1",303)})
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("POST","/",nil))
 if w.Code!=303||w.Header().Get("Location")!="/done?ok=1"||strings.Join(trace,",")!="early,late"{t.Fatal(w.Code,trace)}
 for _,target:=range []string{"https://example.test","//example.test","/%2Fexample.test","/\\example.test","/x\r\nX: yes","/x%0aY"}{
  if err:=(&ControllerResponse{}).Redirect(target,302);err==nil{t.Fatal(target)}
 }
}
func TestDownloadRangeAndHost(t *testing.T){
 h:=AllowedHosts("example.test","localhost:8080")(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if err:=Download(w,r,"relatório.txt","text/plain",time.Time{},strings.NewReader("abcdef"));err!=nil{t.Error(err)}
 }))
 for _,tc:=range []struct{host,method,rng string;status int;body string}{
  {"example.test:443","GET","bytes=1-3",206,"bcd"},
  {"EXAMPLE.TEST","HEAD","",200,""},
  {"localhost:8080","GET","bytes=99-",416,""},
  {"localhost:8081","GET","",400,""},
  {"evil.test","GET","",400,""},
 }{
  r:=httptest.NewRequest(tc.method,"http://"+tc.host+"/",nil);r.Header.Set("Range",tc.rng);r.Header.Set("X-Forwarded-Host","example.test")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=tc.status{t.Fatal(tc,w.Code,w.Body.String())}
  if tc.status<400&&(w.Body.String()!=tc.body||!strings.Contains(w.Header().Get("Content-Disposition"),"attachment")){t.Fatal(tc,w.Body.String(),w.Header())}
 }
}
func TestJSONRequiresSingleBoundedValue(t *testing.T){
 calls:=0
 h:=JSONCommand(func(_ context.Context,v map[string]int)(int,error){calls++;return v["n"],nil})
 for _,tc:=range []struct{body string;status int}{
  {"{\"n\":1}  ",200},{"{\"n\":1} {}",400},{"",400},{"{\"n\":1} junk",400},
  {"{\"n\":1}"+strings.Repeat(" ",maxBody),413},
 }{
  r:=httptest.NewRequest("POST","/",strings.NewReader(tc.body));w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=tc.status{t.Fatalf("status %d want %d",w.Code,tc.status)}
 }
 if calls!=1{t.Fatal(calls)}
}
