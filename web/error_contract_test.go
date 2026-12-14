package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestErrorRendererAndCakeContract(t *testing.T){
	cases:=[]struct{status int;err error}{
		{400,HTTPError{Status:400,Message:"bad fixture"}},
		{401,ErrUnauthorized},{403,ErrForbidden},{404,ErrNotFound},
		{405,HTTPError{Status:405,Message:"method fixture"}},
		{409,ErrConflict},{422,HTTPError{Status:422,Message:"invalid fixture"}},
		{500,errors.New("private-fixture")},{503,HTTPError{Status:503,Message:"private-fixture"}},
	}
	var log bytes.Buffer
	logger:=slog.New(slog.NewTextHandler(&log,nil))
	report:=map[string]any{}
	for _,tc:=range cases{
		action:=func(*http.Request)(string,error){return "",fmt.Errorf("wrapped: %w",tc.err)}
		for _,format:=range []Format{HTMLFormat,JSONFormat,XMLFormat}{
			w:=httptest.NewRecorder()
			r:=httptest.NewRequest("GET","/fixture",nil)
			h:=ErrorHandler{Logger:logger}
			h.Middleware(Present(Presentation{Format:format},action)).ServeHTTP(w,r)
			if w.Code!=tc.status||w.Header().Get("X-Request-ID")==""||strings.Contains(w.Body.String(),"private-fixture"){t.Fatal(tc.status,w.Code,w.Body.String())}
			if format==JSONFormat{
				var data map[string]string
				if err:=json.Unmarshal(w.Body.Bytes(),&data);err!=nil||data["error"]==""{t.Fatal(err,w.Body.String())}
			}
			if format==HTMLFormat {report[fmt.Sprint(tc.status)]=[]any{w.Code,!strings.Contains(w.Body.String(),"private-fixture")}}
			var seen ErrorDetails
			h.Renderer=func(req *http.Request,f Format,detail ErrorDetails)([]byte,string,error){
				if f!=format||req.URL.Path!="/fixture"{t.Fatal(f,req.URL)}
				seen=detail
				return []byte("custom"),"text/plain",nil
			}
			w=httptest.NewRecorder()
			h.Middleware(Present(Presentation{Format:format},action)).ServeHTTP(w,r)
			if w.Code!=tc.status||w.Body.String()!="custom"||seen.Status!=tc.status||seen.RequestID!=w.Header().Get("X-Request-ID")||strings.Contains(seen.Message,"private-fixture"){t.Fatal(w.Code,w.Body.String(),seen)}
		}
	}
	if !strings.Contains(log.String(),"private-fixture"){t.Fatal("private causes not logged")}
	for _,fail:=range []ErrorRenderer{
		func(*http.Request,Format,ErrorDetails)([]byte,string,error){return nil,"",errors.New("renderer failure")},
		func(*http.Request,Format,ErrorDetails)([]byte,string,error){panic("renderer failure")},
		func(*http.Request,Format,ErrorDetails)([]byte,string,error){return []byte("bad"),"text/plain\r\nInjected: yes",nil},
	}{
		h:=ErrorHandler{Logger:logger,Renderer:fail}.Middleware(http.HandlerFunc(func(http.ResponseWriter,*http.Request){panic("private-fixture")}))
		w:=httptest.NewRecorder();r:=httptest.NewRequest("GET","/fixture",nil);r.Header.Set("Accept","application/json")
		h.ServeHTTP(w,r)
		if w.Code!=500||w.Body.String()!=`{"error":"Erro interno"}`{t.Fatal(w.Code,w.Body.String())}
	}
	if cake:=os.Getenv("VEREDA_CAKE_REFERENCE");cake!="" {
		script,err:=filepath.Abs("../reference/cake-standard/errors-fixture.php");if err!=nil{t.Fatal(err)}
		cmd:=exec.CommandContext(t.Context(),"php",script);cmd.Dir=cake
		out,err:=cmd.Output();if err!=nil{if ex,ok:=err.(*exec.ExitError);ok{t.Log(string(ex.Stderr))};t.Fatal(err)}
		raw,err:=json.Marshal(report);if err!=nil{t.Fatal(err)}
		var expected,actual any
		if err=json.Unmarshal(out,&expected);err!=nil{t.Fatal(string(out),err)}
		if err=json.Unmarshal(raw,&actual);err!=nil||!reflect.DeepEqual(expected,actual){t.Fatal(string(out),string(raw),err)}
	}
}
