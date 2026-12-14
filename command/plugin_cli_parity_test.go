package command_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/app"
	"github.com/gabrielsouto/vereda/command"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/container"
	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/web"
)

func TestPluginCLIParity(t *testing.T) {
	var calls []string
	plugin:=app.Plugin{Name:"Fixture",
		Services:func(*container.Registry)error{calls=append(calls,"services");return nil},
		Bootstrap:func(context.Context,*app.Application)error{calls=append(calls,"bootstrap");return nil},
		Events:func(*event.Bus[*app.Application])error{calls=append(calls,"events");return nil},
		Routes:func(_ context.Context,r *web.Router,_ *app.Application)error{
			calls=append(calls,"routes");r.Handle("fixture","GET /fixture",http.HandlerFunc(func(w http.ResponseWriter,_ *http.Request){w.WriteHeader(204)}));return nil
		},
		Middleware:func(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("X-Plugin","yes");next.ServeHTTP(w,r)})},
		Commands:[]console.Command{{Name:"fixture command",Run:func(context.Context,*console.Invocation)error{calls=append(calls,"command");return nil}}},
	}
	available:=[]app.Plugin{plugin}
	path:=filepath.Join(t.TempDir(),"plugins.json")
	run:=program(t,func(p *console.Program)error{return command.Plugins(p,available,path,func()(bool,error){return true,nil})})
	code:=func(args ...string)int{n,_,_:=run("",args...);if n!=0{return 1};return 0}
	read:=func()app.PluginConfig{t.Helper();cfg,err:=app.ReadPlugins(os.DirFS(filepath.Dir(path)),filepath.Base(path));if err!=nil{t.Fatal(err)};return cfg}
	report:=map[string]any{}
	report["unknown"]=code("plugin","load","Absent")
	report["optional"]=code("plugin","load","Absent","--optional")
	report["load"]=code("plugin","load","Fixture","--only-debug","--only-cli","--no-bootstrap","--no-console","--no-middleware","--no-routes","--no-services")
	cfg:=read()
	s:=cfg["Fixture"]
	report["flags"]=map[string]bool{"onlyDebug":s.Environment=="development","onlyCli":s.EntryPoint=="cli","bootstrap":!s.NoBootstrap,"console":!s.NoConsole,"middleware":!s.NoMiddleware,"routes":!s.NoRoutes,"services":!s.NoServices}
	report["optionalFlag"]=cfg["Absent"].Optional
	n,out,diag:=run("","plugin","list","--details")
	var info []struct{Name string;Available,Loaded bool;Settings app.PluginSettings}
	if n!=0||json.Unmarshal([]byte(out),&info)!=nil||len(info)!=2||info[0].Name!="Absent"||info[0].Available||!info[0].Settings.Optional||!info[1].Available||!info[1].Loaded{t.Fatal(n,out,diag)}
	report["listed"]=[]bool{!info[0].Available&&!info[0].Loaded,info[1].Available&&info[1].Loaded}
	n,out,diag=run("","plugin","loaded","--entry-point","cli");if n!=0{t.Fatal(diag)}
	report["loaded"]=strings.Fields(out)
	for _,mode:=range []struct{debug,cli bool;count int}{{true,false,0},{false,true,0},{true,true,1}}{
		got,err:=app.SelectPlugins(available,cfg,mode.debug,mode.cli);if err!=nil||len(got)!=mode.count{t.Fatal(got,err)}
		if mode.count==1{
			a,err:=app.New(got...).Start(t.Context());if err!=nil{t.Fatal(err)}
			w:=httptest.NewRecorder();a.ServeHTTP(w,httptest.NewRequest("GET","/fixture",nil))
			if w.Code!=404||w.Header().Get("X-Plugin")!=""||len(calls)!=0{t.Fatal(w.Code,calls)}
		}
	}
	if code("fixture","command")==0{t.Fatal("console hook disabled")}
	if code("plugin","load","Fixture","--no-events")!=0||!read()["Fixture"].NoEvents{t.Fatal("no-events extension")}
	report["reload"]=code("plugin","load","Fixture")
	cfg=read()
	report["reset"]=cfg["Fixture"]== (app.PluginSettings{Enabled:true})
	selected,err:=app.SelectPlugins(available,cfg,true,false);if err!=nil{t.Fatal(err)}
	a,err:=app.New(selected...).Start(t.Context());if err!=nil{t.Fatal(err)}
	w:=httptest.NewRecorder();a.ServeHTTP(w,httptest.NewRequest("GET","/fixture",nil))
	if w.Code!=204||w.Header().Get("X-Plugin")!="yes"{t.Fatal(w.Code,w.Header())}
	if code("fixture","command")!=0||!reflect.DeepEqual(calls,[]string{"services","events","bootstrap","routes","command"}){t.Fatal(calls)}
	report["unload"]=code("plugin","unload","Fixture")
	report["unloadMissing"]=code("plugin","unload","Fixture")
	report["removeOptional"]=code("plugin","unload","Absent")
	report["empty"]=len(read())==0
	expected:=[]byte(`{"unknown":1,"optional":0,"load":0,"flags":{"onlyDebug":true,"onlyCli":true,"bootstrap":false,"console":false,"middleware":false,"routes":false,"services":false},"optionalFlag":true,"listed":[true,true],"loaded":["Fixture"],"reload":0,"reset":true,"unload":0,"unloadMissing":1,"removeOptional":0,"empty":true}`)
	if cake:=os.Getenv("VEREDA_CAKE_REFERENCE");cake!=""{
		script,err:=filepath.Abs("../reference/cake-standard/plugin-cli-fixture.php");if err!=nil{t.Fatal(err)}
		cmd:=exec.CommandContext(t.Context(),"php",script,t.TempDir());cmd.Dir=cake
		expected,err=cmd.Output();if err!=nil{if ex,ok:=err.(*exec.ExitError);ok{t.Log(string(ex.Stderr))};t.Fatal(err)}
	}
	raw,err:=json.Marshal(report);if err!=nil{t.Fatal(err)}
	var want,got any
	if err=json.Unmarshal(expected,&want);err!=nil{t.Fatal(string(expected),err)}
	if err=json.Unmarshal(raw,&got);err!=nil||!reflect.DeepEqual(want,got){t.Fatal(string(expected),string(raw),err)}
}
