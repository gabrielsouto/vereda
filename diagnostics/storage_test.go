package diagnostics_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/diagnostics"
)

func TestFileHistoryRestartAndLimits(t *testing.T) {
	dir:=filepath.Join(t.TempDir(),"private")
	h,err:=diagnostics.NewFileHistory(3,2,dir)
	if err!=nil{t.Fatal(err)}
	app:=h.Middleware(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(204)}))
	for i:=0;i<4;i++{
		r:=httptest.NewRequest("GET","http://localhost/?token=secret",nil)
		r.RemoteAddr="127.0.0.1:4321"
		w:=httptest.NewRecorder();app.ServeHTTP(w,r)
		if w.Code!=204{t.Fatal(w.Code)}
	}
	first:=h.Records()
	restored,err:=diagnostics.NewFileHistory(2,1,dir)
	if err!=nil{t.Fatal(err)}
	got:=restored.Records()
	if len(got)!=2||got[0].ID!=first[0].ID||got[1].ID!=first[1].ID{t.Fatalf("restored %+v",got)}
	path:=filepath.Join(dir,"history.json")
	data,err:=os.ReadFile(path)
	if err!=nil||strings.Contains(string(data),"secret"){t.Fatalf("data %s err %v",data,err)}
	info,err:=os.Stat(path)
	if err!=nil{t.Fatal(err)}
	if runtime.GOOS!="windows"&&info.Mode().Perm()&0o077!=0{t.Fatal(info.Mode())}
	if err=os.WriteFile(path,[]byte("invalid JSON"),0o600);err!=nil{t.Fatal(err)}
	if _,err=diagnostics.NewFileHistory(2,1,dir);err==nil{t.Fatal("corrupt storage accepted")}
}

func TestPersistenceFailureDoesNotBreakRequest(t *testing.T){
	dir:=filepath.Join(t.TempDir(),"private")
	h,err:=diagnostics.NewFileHistory(2,1,dir)
	if err!=nil{t.Fatal(err)}
	if err=os.RemoveAll(dir);err!=nil{t.Fatal(err)}
	app:=h.Middleware(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(201)}))
	call:=func(path string)*httptest.ResponseRecorder{
		r:=httptest.NewRequest("GET","http://localhost"+path,nil)
		r.RemoteAddr="127.0.0.1:1"
		w:=httptest.NewRecorder();app.ServeHTTP(w,r);return w
	}
	if w:=call("/");w.Code!=201||len(h.Records())!=1{t.Fatal(w.Code)}
	w:=call(diagnostics.DebugPath+"/configuration")
	if w.Code!=200||!strings.Contains(w.Body.String(),"<td>Falhas de persistência</td><td>1</td>")||strings.Contains(w.Body.String(),dir){t.Fatalf("%d %s",w.Code,w.Body)}
}
