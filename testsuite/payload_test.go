package testsuite

import(
 "encoding/json"
 "net/http"
 "net/url"
 "testing"
 "github.com/gabrielsouto/vereda/httpclient"
)
func TestBrowserPayloads(t *testing.T){
 b:=NewBrowser(t,http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  switch r.URL.Path{
  case "/json":
   var data map[string]int
   if json.NewDecoder(r.Body).Decode(&data)!=nil||data["n"]!=1{w.WriteHeader(400);return}
  case "/form":
   if r.ParseForm()!=nil||r.Form.Get("n")!="1"{w.WriteHeader(400);return}
  case "/upload":
   if r.ParseMultipartForm(1024)!=nil{w.WriteHeader(400);return}
   defer r.MultipartForm.RemoveAll()
   f,h,e:=r.FormFile("file")
   if e!=nil{w.WriteHeader(400);return}
   f.Close()
   if h.Filename!="fixture.txt"{w.WriteHeader(400);return}
  }
  http.Redirect(w,r,"/done",303)
 }))
 check:=func(res Response,err error){t.Helper();if err!=nil{t.Fatal(err)};res.AssertRedirect(t,303,"/done")}
 check(b.JSON(t.Context(),"POST","/json",map[string]int{"n":1}))
 check(b.Form(t.Context(),"POST","/form",url.Values{"n":{"1"}}))
 check(b.Multipart(t.Context(),"POST","/upload",nil,[]httpclient.FilePart{{Field:"file",Filename:"fixture.txt",Data:[]byte("ok")}},4096))
}
