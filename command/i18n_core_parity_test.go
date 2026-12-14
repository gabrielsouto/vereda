package command_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/command"
	"github.com/gabrielsouto/vereda/i18n"
)

// The module selection is tested with a tiny isolated core fixture, not a
// mutation of the framework module cache. The real Cake core is extracted
// independently to compare scope and marker diagnostics.
func TestI18nCoreAndMarkersParity(t *testing.T){
	root:=t.TempDir()
	app:=filepath.Join(root,"app")
	core:=filepath.Join(root,"core")
	src:=filepath.Join(app,"src")
	for _,dir:=range []string{src,core}{if err:=os.MkdirAll(dir,0755);err!=nil{t.Fatal(err)}}
	write:=func(name,body string){t.Helper();if err:=os.WriteFile(name,[]byte(body),0600);err!=nil{t.Fatal(err)}}
	write(filepath.Join(core,"go.mod"),"module github.com/gabrielsouto/vereda\n\ngo 1.25.0\n")
	write(filepath.Join(app,"go.mod"),"module example.test/fixture\n\ngo 1.25.0\nrequire github.com/gabrielsouto/vereda v0.0.0\nreplace github.com/gabrielsouto/vereda => ../core\n")
	write(filepath.Join(core,"core.go"),`package fixture
import "github.com/gabrielsouto/vereda/i18n"
func f(t i18n.Translator,key string){ t.Text("vereda","Core message");t.Text("vereda",key) }
`)
	write(filepath.Join(src,"source.go"),`package fixture
import "github.com/gabrielsouto/vereda/i18n"
func f(t i18n.Translator,key string){ t.Text("editorial","Pauta");t.Text("editorial",key) }
`)
	run:=program(t,command.I18nExtract)
	assertApp:=func(dir string){
		t.Helper()
		f,err:=os.Open(filepath.Join(dir,"editorial.pot"));if err!=nil{t.Fatal(err)}
		defer f.Close()
		cat,err:=i18n.ParsePO(f);if err!=nil{t.Fatal(err)}
		if len(cat.Entries)!=1||cat.Entries[0].ID!="Pauta"{t.Fatal(cat.Entries)}
	}
	exists:=func(name string)bool{_,err:=os.Stat(name);if err!=nil&&!os.IsNotExist(err){t.Fatal(err)};return err==nil}
	for _,tc:=range []struct{core,verbose bool}{{false,false},{false,true},{true,false},{true,true}}{
		dir:=t.TempDir();setting:="no";if tc.core{setting="yes"}
		args:=[]string{"i18n","extract","--app",app,"--paths",src,"--output",dir,"--extract-core",setting,"--no-location","--merge","no","--overwrite"}
		if tc.verbose{args=append(args,"--marker-error")}
		code,_,diag:=run("",args...)
		if code!=0||!strings.Contains(diag,"1 marcadores não literais")||strings.Contains(diag,"source.go:")!=tc.verbose||exists(filepath.Join(dir,"vereda.pot"))!=tc.core{t.Fatal(code,diag,tc)}
		assertApp(dir)
		if tc.core{
			data,err:=os.ReadFile(filepath.Join(dir,"vereda.pot"));if err!=nil||!strings.Contains(string(data),`msgid "Core message"`){t.Fatal(string(data),err)}
		}
	}
	if cake:=os.Getenv("VEREDA_CAKE_REFERENCE");cake!="" {
		phpSrc:=filepath.Join(root,"php");if err:=os.Mkdir(phpSrc,0755);err!=nil{t.Fatal(err)}
		write(filepath.Join(phpSrc,"Source.php"),"<?php\n$key='dynamic';\necho __d('editorial','Pauta');\necho __d('editorial',$key);\n")
		for _,tc:=range []struct{core,verbose bool}{{false,false},{false,true},{true,false},{true,true}}{
			dir:=t.TempDir();setting:="no";if tc.core{setting="yes"}
			args:=[]string{"bin/cake.php","i18n","extract","--paths",phpSrc,"--output",dir,"--extract-core",setting,"--no-location","--merge","no","--overwrite"}
			if tc.verbose{args=append(args,"--marker-error")}
			cmd:=exec.CommandContext(t.Context(),"php",args...);cmd.Dir=cake
			raw,err:=cmd.CombinedOutput();out:=string(raw)
			if err!=nil||!strings.Contains(out,"1 marker error(s) detected")||strings.Contains(out,"Invalid marker content in "+filepath.Join(phpSrc,"Source.php"))!=tc.verbose||exists(filepath.Join(dir,"cake.pot"))!=tc.core{t.Fatal(tc,err,out)}
			assertApp(dir)
		}
	}
}
