package diagnostics

import (
	"context"
	"crypto/rand"
	"fmt"
	"html/template"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gabrielsouto/vereda/logging"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/telemetry"
)

const DebugPath = "/_vereda/debug"

// QueryMetric deliberately excludes statements, parameter values and error messages.
type QueryMetric struct {
	Connection, Operation string
	Duration time.Duration
	Failed bool
}

type RequestMetric struct {
	ID, Method string
	Started time.Time
	Status int
	Duration time.Duration
	Queries []QueryMetric
	TotalQueries int
	SQLDuration time.Duration
	Operations [telemetry.KindCount]OperationMetric
	// Explicit developer diagnostics are kept only in memory, never on disk.
	Deprecations map[string]int `json:"-"`
	Variables map[string]Variable `json:"-"`
	OmittedDiagnostics int `json:"-"`
}

type History struct {
	mu sync.Mutex
	records []RequestMetric
	maxRequests, maxQueries int
	inventory Inventory
	storage *fileHistory
	storageFailures uint64
}

func NewHistory(maxRequests, maxQueries int) (*History,error) {
	if maxRequests == 0 { maxRequests = 50 }
	if maxQueries == 0 { maxQueries = 50 }
	if maxRequests < 1 || maxRequests > 500 || maxQueries < 1 || maxQueries > 200 {
		return nil, fmt.Errorf("diagnostics: limites de requests (1–500) e queries (1–200) inválidos")
	}
	return &History{maxRequests:maxRequests,maxQueries:maxQueries},nil
}

type metricKey struct{}
type requestTrace struct {
	mu sync.Mutex
	history *History
	metric RequestMetric
	closed bool
}

func (h *History) Observe(name string, db orm.Queryer) orm.Queryer {
	if len(name)>128 { name=name[:128] }
	return orm.ObserveQueries(db,func(ctx context.Context, m orm.QueryObservation){
		t,_ := ctx.Value(metricKey{}).(*requestTrace)
		if t==nil || t.history!=h {return}
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.closed {return}
		t.metric.TotalQueries++
		t.metric.SQLDuration+=m.Duration
		if len(t.metric.Queries)<h.maxQueries {
			t.metric.Queries=append(t.metric.Queries,QueryMetric{name,m.Operation,m.Duration,m.Failed})
		}
	})
}

// Records returns independent snapshots, newest first.
func (h *History) Records() []RequestMetric {
	h.mu.Lock()
	defer h.mu.Unlock()
	result:=make([]RequestMetric,len(h.records))
	for i,m:=range h.records {
		m.Queries=slices.Clone(m.Queries)
		m.Deprecations=maps.Clone(m.Deprecations)
		m.Variables=maps.Clone(m.Variables)
		result[len(result)-1-i]=m
	}
	return result
}

func (h *History) store(m RequestMetric) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.records)==h.maxRequests {
		copy(h.records,h.records[1:])
		h.records[len(h.records)-1]=m
	} else {h.records=append(h.records,m)}
	if h.storage != nil {
		if err := h.storage.save(h.records); err != nil { h.storageFailures++ }
	}
}

func localRequest(r *http.Request) bool {
	remote,_,err:=net.SplitHostPort(r.RemoteAddr)
	if err!=nil || !net.ParseIP(remote).IsLoopback(){return false}
	host:=r.Host
	if name,_,err:=net.SplitHostPort(host);err==nil {host=name}
	host=strings.TrimPrefix(strings.TrimSuffix(host,"]"),"[")
	if !strings.EqualFold(host,"localhost") && !net.ParseIP(host).IsLoopback(){return false}
	for key:=range r.Header {
		lower:=strings.ToLower(key)
		if lower=="forwarded" || lower=="x-real-ip" || strings.HasPrefix(lower,"x-forwarded-"){return false}
	}
	return r.Header.Get("Sec-Fetch-Site")!="cross-site"
}

type metricWriter struct {
	http.ResponseWriter
	status int
}
func (w *metricWriter) Unwrap() http.ResponseWriter {return w.ResponseWriter}
func (w *metricWriter) WriteHeader(code int) {
	if w.status==0 && (code>=200 || code==101){w.status=code}
	w.ResponseWriter.WriteHeader(code)
}
func (w *metricWriter) Write(p []byte)(int,error){
	if w.status==0 {w.status=200}
	return w.ResponseWriter.Write(p)
}
func (w *metricWriter) FlushError() error {
	if w.status==0 {w.status=200}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// Middleware serves the inspector on direct local requests only. Do not
// enable behind a reverse proxy. The application must enable it explicitly
// in development; remote application traffic is not recorded.
func (h *History) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		local:=localRequest(r)
		if r.URL.Path==DebugPath || strings.HasPrefix(r.URL.Path,DebugPath+"/") {
			if !local {http.NotFound(w,r);return}
			h.inspect(w,r)
			return
		}
		if !local {next.ServeHTTP(w,r);return}
		method:=r.Method
		if !validMethod(method) { method="OTHER" }
		t:=&requestTrace{history:h,metric:RequestMetric{ID:rand.Text(),Method:method,Started:time.Now()}}
		ctx:=logging.WithRequestID(r.Context(),t.metric.ID)
		ctx=context.WithValue(ctx,metricKey{},t)
		ctx=telemetry.WithObserver(ctx,t.observe)
		w.Header().Set("X-Request-ID",t.metric.ID)
		rec:=&metricWriter{ResponseWriter:w}
		completed:=false
		defer func(){
			t.mu.Lock()
			t.closed=true
			t.metric.Duration=time.Since(t.metric.Started)
			t.metric.Status=rec.status
			if t.metric.Status==0 {if completed {t.metric.Status=200}else{t.metric.Status=500}}
			m:=t.metric
			t.mu.Unlock()
			h.store(m)
		}()
		next.ServeHTTP(rec,r.WithContext(ctx))
		completed=true
	})
}

var panel=template.Must(template.New("debug").Parse(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><title>Vereda Debug</title></head><body>
<h1>Vereda Debug</h1><nav><a href="/_vereda/debug">Histórico de requisições</a> · <a href="/_vereda/debug/environment">Ambiente</a> · <a href="/_vereda/debug/routes">Rotas</a> · <a href="/_vereda/debug/plugins">Plugins</a> · <a href="/_vereda/debug/packages">Pacotes</a> · <a href="/_vereda/debug/files">Arquivos</a> · <a href="/_vereda/debug/configuration">Configuração</a></nav>
{{if .Section}}<h2>{{.Section.Title}}</h2><table><thead><tr><th>Nome</th><th>Valor</th></tr></thead><tbody>{{range .Section.Rows}}<tr><td>{{.Name}}</td><td>{{.Value}}</td></tr>{{else}}<tr><td colspan="2">Nenhum registro.</td></tr>{{end}}</tbody></table>{{else}}
{{if .Detail}}<h2>Request {{.Detail.ID}}</h2>
<p>{{.Detail.Method}} · HTTP {{.Detail.Status}} · Tempo {{.Detail.Duration}} · SQL {{.Detail.SQLDuration}} · {{.Detail.TotalQueries}} operações</p>
<h2>SQL</h2><p>Somente métricas; SQL e parâmetros não são armazenados.</p>
<table><thead><tr><th>Conexão</th><th>Operação</th><th>Tempo</th><th>Falhou</th></tr></thead><tbody>
{{range .Detail.Queries}}<tr><td>{{.Connection}}</td><td>{{.Operation}}</td><td>{{.Duration}}</td><td>{{.Failed}}</td></tr>{{end}}
</tbody></table><h2>Operações</h2><p>Cache, e-mail, logs, sessões e renderização: somente métricas.</p><table><thead><tr><th>Operação</th><th>Total</th><th>Sem resultado</th><th>Falhas</th><th>Tempo acumulado</th></tr></thead><tbody>{{range .Operations}}<tr><td>{{.Name}}</td><td>{{.Count}}</td><td>{{.Misses}}</td><td>{{.Failures}}</td><td>{{.Duration}}</td></tr>{{end}}</tbody></table>
<h2>Depreciações</h2><table><thead><tr><th>Código</th><th>Ocorrências</th></tr></thead><tbody>{{range $code,$count:=.Detail.Deprecations}}<tr><td>{{$code}}</td><td>{{$count}}</td></tr>{{else}}<tr><td colspan="2">Nenhuma depreciação declarada.</td></tr>{{end}}</tbody></table>
<h2>Variáveis de diagnóstico</h2><p>Somente métricas numéricas e booleanas registradas explicitamente; não persistidas.</p><table><thead><tr><th>Nome</th><th>Valor</th></tr></thead><tbody>{{range $name,$value:=.Detail.Variables}}<tr><td>{{$name}}</td><td>{{$value}}</td></tr>{{else}}<tr><td colspan="2">Nenhuma variável registrada.</td></tr>{{end}}</tbody></table>
<p>Diagnósticos omitidos pelo limite: {{.Detail.OmittedDiagnostics}}</p>{{else}}<h2>Histórico</h2><table><thead><tr><th>Request</th><th>Método</th><th>Status</th><th>Tempo</th><th>SQL</th></tr></thead><tbody>
{{range .Records}}<tr><td><a href="/_vereda/debug/{{.ID}}">{{.ID}}</a></td><td>{{.Method}}</td><td>{{.Status}}</td><td>{{.Duration}}</td><td>{{.TotalQueries}}</td></tr>{{else}}<tr><td colspan="5">Nenhuma requisição registrada.</td></tr>{{end}}
</tbody></table>{{end}}{{end}}</body></html>`))

func (h *History) inspect(w http.ResponseWriter,r *http.Request){
	w.Header().Set("Cache-Control","no-store")
	w.Header().Set("Content-Security-Policy","default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("X-Content-Type-Options","nosniff")
	w.Header().Set("X-Frame-Options","DENY")
	if r.Method!="GET" && r.Method!="HEAD" {w.Header().Set("Allow","GET, HEAD");http.Error(w,"Method not allowed",405);return}
	data:=struct{Records []RequestMetric; Detail *RequestMetric; Section *Panel; Operations []OperationRow}{Records:h.Records()}
	if r.URL.Path!=DebugPath && r.URL.Path!=DebugPath+"/" {
		id:=strings.TrimPrefix(r.URL.Path,DebugPath+"/")
		if section,ok:=h.section(id);ok {
			data.Section=&section
		} else {
			for i:=range data.Records {if data.Records[i].ID==id {data.Detail=&data.Records[i];break}}
			if data.Detail==nil {http.NotFound(w,r);return}
			data.Operations=operationRows(data.Detail.Operations)
		}
	}
	w.Header().Set("Content-Type","text/html; charset=utf-8")
	if r.Method!="HEAD" {_=panel.Execute(w,data)}
}
