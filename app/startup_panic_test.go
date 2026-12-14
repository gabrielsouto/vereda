package app

import(
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/web"
)

func TestStartupPanicDoesNotPublishApplication(t *testing.T){
	for name,plugin:=range map[string]Plugin{
		"bootstrap":{Name:"Fixture",Bootstrap:func(context.Context,*Application)error{panic("private-fixture")}},
		"routes":{Name:"Fixture",Routes:func(context.Context,*web.Router,*Application)error{panic("private-fixture")}},
	}{
		t.Run(name,func(t *testing.T){
			b:=New(plugin)
			a,err:=b.Start(t.Context())
			var failure *StartupPanic
			if a!=nil||!errors.As(err,&failure)||failure.Value!="private-fixture"||len(failure.Stack)==0||strings.Contains(err.Error(),"private-fixture"){t.Fatal(a,err)}
			if a,err=b.Start(t.Context());a!=nil||!errors.Is(err,ErrAlreadyStarted){t.Fatal(a,err)}
		})
	}
}
