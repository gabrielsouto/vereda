package diagnostics

import (
	"context"
	"fmt"
	"math"
	"regexp"
)

const explicitLimit = 32

var diagnosticName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,63}$`)

type Variable struct {
	number float64
	flag bool
	boolean bool
}

func (v Variable) String() string {
	if v.boolean { return fmt.Sprint(v.flag) }
	return fmt.Sprint(v.number)
}

func traceFor(ctx context.Context) *requestTrace {
	if ctx == nil { return nil }
	t,_:=ctx.Value(metricKey{}).(*requestTrace)
	return t
}

// Deprecation counts a stable, application-defined code, not a message or
// stack trace. Go has no PHP-style runtime deprecation notice; call this at
// deprecated compatibility entrypoints. Never pass user-controlled strings.
func Deprecation(ctx context.Context, code string) {
	t:=traceFor(ctx)
	if t==nil || !diagnosticName.MatchString(code) {return}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed{return}
	if _,ok:=t.metric.Deprecations[code];!ok && len(t.metric.Deprecations)>=explicitLimit {
		t.metric.OmittedDiagnostics++
		return
	}
	if t.metric.Deprecations==nil {t.metric.Deprecations=make(map[string]int)}
	t.metric.Deprecations[code]++
}

// Number and Flag expose only explicitly selected operational metrics, in
// memory. Never pass identifiers, amounts, credentials or personal values.
// Calls with the same name replace its value; invalid names/NaN/Inf are ignored.
func Number(ctx context.Context, name string, value float64) {
	if math.IsNaN(value)||math.IsInf(value,0){return}
	setVariable(ctx,name,Variable{number:value})
}

func Flag(ctx context.Context,name string,value bool) {
	setVariable(ctx,name,Variable{boolean:true,flag:value})
}

func setVariable(ctx context.Context,name string,value Variable) {
	t:=traceFor(ctx)
	if t==nil||!diagnosticName.MatchString(name){return}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed{return}
	if _,ok:=t.metric.Variables[name];!ok&&len(t.metric.Variables)>=explicitLimit{
		t.metric.OmittedDiagnostics++
		return
	}
	if t.metric.Variables==nil{t.metric.Variables=make(map[string]Variable)}
	t.metric.Variables[name]=value
}
