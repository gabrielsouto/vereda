package diagnostics_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/diagnostics"
	"github.com/gabrielsouto/vereda/logging"
	"github.com/gabrielsouto/vereda/mailer"
	"github.com/gabrielsouto/vereda/telemetry"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

func TestOperationPanels(t *testing.T) {
	h,err:=diagnostics.NewHistory(2,2)
	if err!=nil {t.Fatal(err)}
	h.SetInventory(diagnostics.Inventory{Plugins:[]diagnostics.InfoRow{{Name:"<Example>",Value:"active"}}})
	c:=&cache.Cache{Name:"default",Store:&cache.Memory{}}
	var logOutput bytes.Buffer
	logger:=logging.New(logging.Destination{AnyChannel:true,Handler:slog.NewTextHandler(&logOutput,nil)})
	transport:=&mailer.Memory{}
	m:=&mailer.Mailer{Transport:transport,From:mailer.Addr("from@example.test","")}
	v,err:=view.New(fstest.MapFS{"layout/default.html":{Data:[]byte(`{{template "content" .}}`)},"page.html":{Data:[]byte(`{{.}}`)}})
	if err!=nil{t.Fatal(err)}
	session:=web.ServerSession[string]{Name:"session",Store:&web.MemorySessionStore[string]{}}
	app:=h.Middleware(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		ctx:=r.Context()
		var value string
		_,_=c.Read(ctx,"private-key",&value)
		if err:=c.Write(ctx,"private-key","private-value");err!=nil {t.Error(err)}
		_,_=c.Read(ctx,"private-key",&value)
		_,_=c.Read(ctx,"invalid/key",&value)
		msg:=m.New()
		msg.To=[]mailer.Address{mailer.Addr("private@example.test","")}
		msg.Text="private-message"
		if err:=m.Send(ctx,msg);err!=nil{t.Error(err)}
		if err:=m.Send(ctx,m.New());err==nil{t.Error("expected mail failure")}
		logger.ErrorContext(ctx,"private-log")
		_,_,_=session.Read(r)
		if err:=session.Write(w,r,"private-session");err!=nil{t.Error(err)}
		if err:=v.Render(w,r,"page","private-view");err!=nil{t.Error(err)}
	}))
	call:=func(path string)*httptest.ResponseRecorder{
		r:=httptest.NewRequest("GET","http://localhost"+path,nil)
		r.RemoteAddr="127.0.0.1:9999"
		w:=httptest.NewRecorder();app.ServeHTTP(w,r);return w
	}
	w:=call("/")
	record:=h.Records()[0]
	for kind,want:=range map[telemetry.Kind][3]int{
		telemetry.CacheRead:{3,1,1},telemetry.CacheWrite:{1,0,0},telemetry.MailSend:{2,0,1},
		telemetry.LogError:{1,0,0},telemetry.ViewRender:{1,0,0},telemetry.SessionRead:{1,1,0},telemetry.SessionWrite:{1,0,0},
	}{
		got:=record.Operations[kind]
		if [3]int{got.Count,got.Misses,got.Failures}!=want{t.Errorf("kind %d: %+v",kind,got)}
	}
	if w.Code!=200||len(transport.Messages())!=1||!strings.Contains(logOutput.String(),"private-log"){t.Fatal("application behavior changed")}
	// No request context, no metric.
	_=c.Write(context.Background(),"another","secret")
	panel:=call(diagnostics.DebugPath+"/"+record.ID)
	if panel.Code!=200||!strings.Contains(panel.Body.String(),"Cache: leitura")||strings.Contains(panel.Body.String(),"private-"){t.Fatalf("panel %d %s",panel.Code,panel.Body)}
	plugins:=call(diagnostics.DebugPath+"/plugins")
	if !strings.Contains(plugins.Body.String(),"&lt;Example&gt;"){t.Fatal(plugins.Body.String())}
	if len(h.Records())!=1{t.Fatal("inspector recorded itself")}
}
