package diagnostics

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
)

const maxHistoryBytes = 32 << 20
const historyFilename = "history.json"
const historyVersion = 1

type fileHistory struct { dir string }

type historyDocument struct {
	Version int
	Records []RequestMetric
}

// NewFileHistory restores the last bounded history from a private directory.
// Use a separate directory for each running development process. Saving is
// synchronous and atomic; failures are counted without failing the request.
func NewFileHistory(maxRequests, maxQueries int, directory string) (*History, error) {
	h, err := NewHistory(maxRequests,maxQueries)
	if err != nil { return nil,err }
	if directory == "" { return nil,errors.New("diagnostics: diretório de histórico obrigatório") }
	directory,err=filepath.Abs(directory)
	if err!=nil{return nil,err}
	if err=os.MkdirAll(directory,0o700);err!=nil{return nil,err}
	info,err:=os.Lstat(directory)
	if err!=nil{return nil,err}
	if !info.IsDir() || !privateMode(info.Mode()) {
		return nil,errors.New("diagnostics: diretório de histórico deve ser privado e não pode ser symlink")
	}
	storage:=&fileHistory{dir:directory}
	h.records,err=storage.load(h.maxRequests,h.maxQueries)
	if err!=nil{return nil,err}
	h.storage=storage
	return h,nil
}

func privateMode(mode os.FileMode) bool {
	// On Windows, protection depends on the ACL of the directory chosen
	// by the developer; Go's Unix permission bits cannot verify that ACL.
	return runtime.GOOS=="windows" || mode.Perm()&0o077==0
}

func (f *fileHistory) load(maxRequests,maxQueries int) ([]RequestMetric,error) {
	path:=filepath.Join(f.dir,historyFilename)
	info,err:=os.Lstat(path)
	if errors.Is(err,os.ErrNotExist){return nil,nil}
	if err!=nil{return nil,err}
	if !info.Mode().IsRegular() || !privateMode(info.Mode()) || info.Size()>maxHistoryBytes {
		return nil,errors.New("diagnostics: arquivo de histórico inválido ou não privado")
	}
	file,err:=os.Open(path)
	if err!=nil{return nil,err}
	defer file.Close()
	data,err:=io.ReadAll(io.LimitReader(file,maxHistoryBytes+1))
	if err!=nil{return nil,err}
	if len(data)>maxHistoryBytes{return nil,errors.New("diagnostics: histórico excede o limite")}
	var doc historyDocument
	if err=json.Unmarshal(data,&doc);err!=nil{return nil,errors.New("diagnostics: histórico JSON inválido")}
	if doc.Version!=historyVersion || len(doc.Records)>500 {
		return nil,errors.New("diagnostics: versão ou quantidade de histórico inválida")
	}
	ids:=map[string]bool{}
	for i:=range doc.Records{
		m:=&doc.Records[i]
		if !validRecord(*m) || ids[m.ID] {return nil,errors.New("diagnostics: registro de histórico inválido")}
		ids[m.ID]=true
		if len(m.Queries)>maxQueries {m.Queries=slices.Clone(m.Queries[:maxQueries])}
	}
	if len(doc.Records)>maxRequests {doc.Records=slices.Clone(doc.Records[len(doc.Records)-maxRequests:])}
	return doc.Records,nil
}

var requestIDPattern=regexp.MustCompile(`^[A-Z2-7]{26,128}$`)

func validMethod(m string) bool {
	switch m {case "GET","HEAD","POST","PUT","PATCH","DELETE","OPTIONS","CONNECT","TRACE","OTHER":return true}
	return false
}

func validRecord(m RequestMetric) bool {
	if !requestIDPattern.MatchString(m.ID) || !validMethod(m.Method) || m.Started.IsZero() ||
		m.Status<100 || m.Status>999 || m.Duration<0 || m.SQLDuration<0 ||
		len(m.Queries)>200 || m.TotalQueries<len(m.Queries) {return false}
	for _,q:=range m.Queries{
		if len(q.Connection)>128 || q.Duration<0 || (q.Operation!="query" && q.Operation!="exec"){return false}
	}
	for _,op:=range m.Operations{
		if op.Count<0 || op.Misses<0 || op.Failures<0 || op.Misses>op.Count || op.Failures>op.Count-op.Misses || op.Duration<0{return false}
	}
	return true
}

func (f *fileHistory) save(records []RequestMetric) error {
	data,err:=json.Marshal(historyDocument{Version:historyVersion,Records:records})
	if err!=nil{return err}
	if len(data)>maxHistoryBytes{return fmt.Errorf("diagnostics: histórico excede o limite")}
	file,err:=os.CreateTemp(f.dir,".history-*.tmp")
	if err!=nil{return err}
	defer os.Remove(file.Name())
	if _,err=file.Write(data);err!=nil{_ = file.Close();return err}
	if err=file.Sync();err!=nil{_ = file.Close();return err}
	if err=file.Close();err!=nil{return err}
	return os.Rename(file.Name(),filepath.Join(f.dir,historyFilename))
}
