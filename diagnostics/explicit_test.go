package diagnostics_test

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gabrielsouto/vereda/diagnostics"
)

func TestExplicitDiagnostics(t *testing.T) {
	dir:=filepath.Join(t.TempDir(),"debug")
	h,err:=diagnostics.NewFileHistory(2,1,dir)
	if err!=nil {t.Fatal(err)}
	var captured context.Context
	app:=h.Middleware(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		captured=r.Context()
		var wg sync.WaitGroup
		for i:=0;i<10;i++{
			wg.Add(1)
			go func(){
				defer wg.Done()
				diagnostics.Deprecation(captured,"legacy.operation")
			}()
		}
		wg.Wait()
		diagnostics.Number(captured,"rows.processed",2)
		diagnostics.Number(captured,"rows.processed",7)
		diagnostics.Flag(captured,"cache.warm",true)
		diagnostics.Number(captured,"bad number",42)
		diagnostics.Number(captured,"nan",math.NaN())
		for i:=0;i<40;i++{
			diagnostics.Number(captured,fmt.Sprintf("metric.%d",i),float64(i))
			diagnostics.Deprecation(captured,fmt.Sprintf("legacy.%d",i))
		}
		w.WriteHeader(204)
	}))
	call:=func(path string)*httptest.ResponseRecorder{
		r:=httptest.NewRequest("GET","http://localhost"+path,nil)
		r.RemoteAddr="127.0.0.1:1"
		w:=httptest.NewRecorder();app.ServeHTTP(w,r);return w
	}
	if w:=call("/");w.Code!=204{t.Fatal(w.Code)}
	diagnostics.Deprecation(captured,"too.late")
	diagnostics.Number(captured,"rows.processed",999)
	m:=h.Records()[0]
	if m.Deprecations["legacy.operation"]!=10||len(m.Deprecations)!=32||len(m.Variables)!=32||m.Variables["rows.processed"].String()!="7"||m.Variables["cache.warm"].String()!="true"||m.OmittedDiagnostics!=19{t.Fatalf("%+v",m)}
	delete(m.Deprecations,"legacy.operation")
	delete(m.Variables,"rows.processed")
	w:=call(diagnostics.DebugPath+"/"+m.ID)
	if w.Code!=200||!strings.Contains(w.Body.String(),"<td>legacy.operation</td><td>10</td>")||!strings.Contains(w.Body.String(),"<td>rows.processed</td><td>7</td>")||strings.Contains(w.Body.String(),"too.late"){t.Fatalf("%d %s",w.Code,w.Body)}
	raw,err:=os.ReadFile(filepath.Join(dir,"history.json"))
	if err!=nil||strings.Contains(string(raw),"legacy.operation")||strings.Contains(string(raw),"rows.processed"){t.Fatalf("explicit diagnostics persisted: %s %v",raw,err)}
	restored,err:=diagnostics.NewFileHistory(2,1,dir)
	if err!=nil{t.Fatal(err)}
	if m:=restored.Records()[0];len(m.Deprecations)!=0||len(m.Variables)!=0{t.Fatal(m)}
}
