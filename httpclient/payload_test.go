package httpclient

import (
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPayloadsCookiesAndAuthentication(t *testing.T){
	server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		switch r.URL.Path{
		case "/login":
			user,pass,ok:=r.BasicAuth()
			if !ok||user!="fixture"||pass!="password"{w.WriteHeader(401);return}
			http.SetCookie(w,&http.Cookie{Name:"session",Value:"fixture",Path:"/"})
			w.WriteHeader(204)
		case "/json":
			if c,err:=r.Cookie("session");err!=nil||c.Value!="fixture"{w.WriteHeader(401);return}
			body,_:=io.ReadAll(r.Body)
			if string(body)!="{\"value\":7}"{w.WriteHeader(400);return}
			w.Header().Set("Content-Type","application/problem+json")
			w.Write([]byte("{\"ok\":true}"))
		case "/form":
			if err:=r.ParseForm();err!=nil||r.Form.Get("name")!="a & b"{w.WriteHeader(400);return}
			w.WriteHeader(204)
		case "/upload":
			if err:=r.ParseMultipartForm(1024);err!=nil{w.WriteHeader(400);return}
			defer r.MultipartForm.RemoveAll()
			f,h,err:=r.FormFile("file")
			if err!=nil{w.WriteHeader(400);return}
			defer f.Close()
			b,_:=io.ReadAll(f)
			if h.Filename!="fixture.txt"||string(b)!="hello"||r.FormValue("note")!="ok"{w.WriteHeader(400);return}
			w.WriteHeader(204)
		}
	}))
	defer server.Close()
	jar,_:=cookiejar.New(nil)
	client:=New(Options{Jar:jar})
	req,_:=http.NewRequestWithContext(t.Context(),"POST",server.URL+"/login",nil)
	req.SetBasicAuth("fixture","password")
	check:=func(req *http.Request,want int)*http.Response{
		t.Helper()
		result,err:=client.Do(req)
		if err!=nil||result.Response.StatusCode!=want{t.Fatalf("response %+v %v",result,err)}
		return result.Response
	}
	check(req,204).Body.Close()
	req,err:=JSONRequest(t.Context(),"POST",server.URL+"/json",map[string]int{"value":7})
	if err!=nil{t.Fatal(err)}
	var data map[string]bool
	if err=DecodeJSON(check(req,200),1024,&data);err!=nil||!data["ok"]{t.Fatal(data,err)}
	req,err=FormRequest(t.Context(),"POST",server.URL+"/form",url.Values{"name":{"a & b"}})
	if err!=nil{t.Fatal(err)}
	check(req,204).Body.Close()
	req,err=MultipartRequest(t.Context(),"POST",server.URL+"/upload",url.Values{"note":{"ok"}},[]FilePart{{Field:"file",Filename:"fixture.txt",Data:[]byte("hello")}},4096)
	if err!=nil||req.GetBody==nil{t.Fatal(err)}
	check(req,204).Body.Close()
	if _,err=MultipartRequest(t.Context(),"POST",server.URL,nil,[]FilePart{{Field:"file",Filename:"x",Data:[]byte("hello")}},5);!errors.Is(err,ErrBodyLimit){t.Fatal(err)}
}
type trackedBody struct{io.Reader;closed bool}
func(b *trackedBody)Close()error{b.closed=true;return nil}
func TestBoundedResponse(t *testing.T){
	for _,tc:=range []struct{body,kind string;limit int64;want error}{
		{"123","application/json",2,ErrBodyLimit},
		{"123","application/json",3,nil},
	}{
		body:=&trackedBody{Reader:strings.NewReader(tc.body)}
		res:=&http.Response{Body:body,Header:http.Header{"Content-Type":{tc.kind}}}
		var v int
		if err:=DecodeJSON(res,tc.limit,&v);!errors.Is(err,tc.want)||!body.closed{t.Fatal(err,body.closed)}
	}
	for _,raw:=range []string{"1 2","","{"}{
		res:=&http.Response{Body:io.NopCloser(strings.NewReader(raw)),Header:http.Header{"Content-Type":{"application/json"}}}
		var v int
		if err:=DecodeJSON(res,100,&v);err==nil{t.Fatal(raw)}
	}
}
