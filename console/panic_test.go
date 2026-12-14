package console

import(
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRecoverCommandPanic(t *testing.T){
	p:=New("fixture")
	if err:=p.Register(Command{Name:"panic",Run:func(context.Context,*Invocation)error{panic("private-fixture")}});err!=nil{t.Fatal(err)}
	var value any
	var stack []byte
	p.OnPanic(func(_ context.Context,v any,s []byte){value=v;stack=s})
	var diag bytes.Buffer
	if code:=p.ExecuteCLI(t.Context(),[]string{"panic"},Streams{Err:&diag});code!=ExitError||diag.String()!="falha interna do comando\n"||value!="private-fixture"||!strings.Contains(string(stack),"TestRecoverCommandPanic"){t.Fatal(code,diag.String(),value)}
	p.OnPanic(func(context.Context,any,[]byte){panic("broken sink")})
	if code:=p.Execute(t.Context(),[]string{"panic"},Streams{});code!=ExitError{t.Fatal(code)}
}
