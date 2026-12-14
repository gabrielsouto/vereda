package diagnostics_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	
	"github.com/gabrielsouto/vereda/diagnostics"
	"github.com/gabrielsouto/vereda/logging"
)

type fakeDB struct{}
func(fakeDB) QueryContext(context.Context,string,...any)(*sql.Rows,error){return nil,errors.New("secret-error")}
func(fakeDB) ExecContext(context.Context,string,...any)(sql.Result,error){return nil,nil}

func TestHistoryLimitsAndPrivacy(t *testing.T){
	h,err:=diagnostics.NewHistory(2,1)
	if err!=nil{t.Fatal(err)}
	db:=h.Observe("default",fakeDB{})
	app:=h.Middleware(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		_,_=db.ExecContext(r.Context(),"secret-sql","secret-param")
		_,_=db.QueryContext(r.Context(),"secret-sql")
		w.Header().Set("X-Test-ID",logging.RequestID(r.Context()))
		w.WriteHeader(201)
	}))
	request:=func(url,remote string,headers map[string]string)*httptest.ResponseRecorder{
		r:=httptest.NewRequest("GET",url,nil)
		r.RemoteAddr=remote
		for k,v:=range headers{r.Header.Set(k,v)}
		w:=httptest.NewRecorder()
		app.ServeHTTP(w,r)
		return w
	}
	var ids []string
	for i:=0;i<3;i++{
		w:=request("http://localhost/path-secret?token=secret-url","127.0.0.1:1",map[string]string{"Cookie":"secret-cookie","X-Request-ID":"spoof"})
		id:=w.Header().Get("X-Request-ID")
		if w.Code!=201 || id=="" || id=="spoof" || id!=w.Header().Get("X-Test-ID"){t.Fatalf("response: %v",w)}
		ids=append(ids,id)
	}
	records:=h.Records()
	if len(records)!=2 || records[0].ID!=ids[2] || records[1].ID!=ids[1] || records[0].TotalQueries!=2 || len(records[0].Queries)!=1 || records[0].Status!=201 {t.Fatalf("records: %+v",records)}
	records[0].Queries[0].Connection="mutated"
	if h.Records()[0].Queries[0].Connection!="default"{t.Fatal("snapshot aliases history")}
	for _,case_:=range []struct{url,remote string; headers map[string]string}{
		{"http://localhost/_vereda/debug","192.0.2.1:1",nil},
		{"http://evil.test/_vereda/debug","127.0.0.1:1",nil},
		{"http://localhost/_vereda/debug","127.0.0.1:1",map[string]string{"X-Forwarded-For":"192.0.2.1"}},
		{"http://localhost/_vereda/debug","127.0.0.1:1",map[string]string{"Sec-Fetch-Site":"cross-site"}},
	}{if w:=request(case_.url,case_.remote,case_.headers);w.Code!=404{t.Fatalf("access: %d",w.Code)}}
	w:=request("http://localhost/_vereda/debug/"+ids[2],"127.0.0.1:1",nil)
	if w.Code!=200 || w.Header().Get("Cache-Control")!="no-store" || !strings.Contains(w.Body.String(),"default") || strings.Contains(w.Body.String(),"secret-"){t.Fatalf("panel: %d %s",w.Code,w.Body)}
	if w:=request("http://localhost/_vereda/debug/"+ids[0],"127.0.0.1:1",nil);w.Code!=404{t.Fatal("eviction")}
	if len(h.Records())!=2{t.Fatal("inspector recorded itself")}
	if _,err:=diagnostics.NewHistory(501,1);err==nil{t.Fatal("invalid limit")}
}
