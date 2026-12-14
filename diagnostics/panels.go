package diagnostics

import (
	"fmt"
	"io/fs"
	"runtime"
	"runtime/debug"
	"slices"
	"time"

	"github.com/gabrielsouto/vereda/telemetry"
)

type OperationMetric struct {
	Count, Misses, Failures int
	Duration time.Duration
}

func (t *requestTrace) observe(m telemetry.Observation) {
	if m.Kind >= telemetry.KindCount { return }
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed { return }
	total := &t.metric.Operations[m.Kind]
	total.Count++
	total.Duration += m.Duration
	switch m.Outcome {
	case telemetry.Miss: total.Misses++
	case telemetry.Failure: total.Failures++
	}
}

type OperationRow struct {
	Name string
	OperationMetric
}

func operationRows(metrics [telemetry.KindCount]OperationMetric) []OperationRow {
	names := [...]string{
		"Cache: leitura", "Cache: gravação", "Cache: exclusão", "Cache: limpeza", "Cache: adição", "Cache: contador",
		"E-mail: envio", "View: renderização", "Sessão: leitura", "Sessão: gravação", "Sessão: renovação", "Sessão: limpeza",
		"Log: debug", "Log: info", "Log: warning", "Log: error",
	}
	rows := make([]OperationRow, 0, len(names))
	for i, name := range names { rows = append(rows, OperationRow{name, metrics[i]}) }
	return rows
}

type InfoRow struct { Name, Value string }
type Panel struct { Title string; Rows []InfoRow }

// Inventory is an explicit allowlist of startup metadata. Never supply
// configuration secrets, environment variables, session values or file contents.
type Inventory struct {
	Routes, Plugins, Files, Configuration []InfoRow
}

func limitedRows(rows []InfoRow) []InfoRow {
	const limit = 500
	if len(rows) > limit {
		rows = append(slices.Clone(rows[:limit]), InfoRow{"…", fmt.Sprintf("%d registros omitidos",len(rows)-limit)})
	} else { rows = slices.Clone(rows) }
	for i := range rows {
		for _, field := range []*string{&rows[i].Name,&rows[i].Value} {
			if len(*field)>512 { *field=(*field)[:512]+"…" }
		}
	}
	return rows
}

func (h *History) SetInventory(i Inventory) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.inventory=Inventory{limitedRows(i.Routes),limitedRows(i.Plugins),limitedRows(i.Files),limitedRows(i.Configuration)}
}

// EmbeddedFiles lists logical files only; never opens their contents.
func EmbeddedFiles(source fs.FS) ([]InfoRow,error) {
	var rows []InfoRow
	count := 0
	err:=fs.WalkDir(source,".",func(name string,d fs.DirEntry,err error)error{
		if err!=nil{return err}
		if d.IsDir(){return nil}
		count++
		if len(rows)<500 {rows=append(rows,InfoRow{name,"Embarcado"})}
		return nil
	})
	if err!=nil{return nil,err}
	if count>len(rows){rows=append(rows,InfoRow{"…",fmt.Sprintf("%d arquivos omitidos",count-len(rows))})}
	return rows,nil
}

func (h *History) section(name string) (Panel,bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch name {
	case "environment":
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		return Panel{"Ambiente Go",[]InfoRow{
			{"Versão",runtime.Version()},{"Sistema",runtime.GOOS},{"Arquitetura",runtime.GOARCH},
			{"CPUs",fmt.Sprint(runtime.NumCPU())},{"Goroutines",fmt.Sprint(runtime.NumGoroutine())},
			{"Heap alocado (bytes)",fmt.Sprint(memory.HeapAlloc)},{"Ciclos GC",fmt.Sprint(memory.NumGC)},
		}},true
	case "routes": return Panel{"Rotas nomeadas",h.inventory.Routes},true
	case "plugins": return Panel{"Plugins ativos",h.inventory.Plugins},true
	case "files": return Panel{"Arquivos embarcados",h.inventory.Files},true
	case "configuration":
		rows:=slices.Clone(h.inventory.Configuration)
		storage:="Memória"
		if h.storage!=nil {storage="Arquivo privado"}
		rows=append(rows,InfoRow{"Histórico",storage},
			InfoRow{"Limite de requisições",fmt.Sprint(h.maxRequests)},
			InfoRow{"Limite de consultas",fmt.Sprint(h.maxQueries)},
			InfoRow{"Falhas de persistência",fmt.Sprint(h.storageFailures)})
		return Panel{"Configuração sem credenciais",rows},true
	case "packages":
		var rows []InfoRow
		if info,ok:=debug.ReadBuildInfo();ok{
			rows=append(rows,InfoRow{info.Main.Path,info.Main.Version})
			for _,dep:=range info.Deps{
				// Replacement paths may identify a private filesystem: omit them.
				rows=append(rows,InfoRow{dep.Path,dep.Version})
			}
		}
		return Panel{"Módulos compilados",limitedRows(rows)},true
	}
	return Panel{},false
}
