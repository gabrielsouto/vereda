package bake

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/gabrielsouto/vereda/console"
)

type extensionKind struct {
	name, dir, suffix, summary string
}

var extensionKinds = []extensionKind{
	{"behavior", "model/behavior", "", "Gera um comportamento de Table e teste."},
	{"cell", "view/cell", "", "Gera uma Cell, fragmento HTML e teste."},
	{"command_helper", "", "_helper", "Gera um helper de console e teste."},
	{"component", "controller/component", "", "Gera um componente de controller e teste."},
	{"enum", "model/enum", "", "Gera enum de strings, validação e teste."},
	{"form", "form", "", "Gera um formulário tipado independente e teste."},
	{"helper", "view/helper", "", "Gera um helper de template e teste."},
	{"mailer", "mailer", "", "Gera um mailer, templates e teste de envio."},
	{"middleware", "middleware", "", "Gera um middleware HTTP e teste."},
	{"plugin", "plugins", "", "Gera um plugin compilável com rota e teste."},
}

var extensionName = regexp.MustCompile(`^[a-z][a-z0-9]*(?:_[a-z][a-z0-9]*)*$`)

type enumCase struct { Name, Value string }
type extensionData struct {
	Name, Type, Func, Label string
	Cases []enumCase
}

// Extension gera pontos de extensão tipados do framework. O código e seus
// testes são independentes de um banco. A aplicação escolhe onde registrar
// cada extensão; o gerador não modifica arquivos escritos pelo usuário.
func (t Templates) Extension(kind, name, commands, values string) ([]File,error) {
	if len(name)>60 || !extensionName.MatchString(name) {
		return nil,fmt.Errorf("bake: nome inválido %q; use snake_case",name)
	}
	var k *extensionKind
	for i := range extensionKinds {
		if extensionKinds[i].name==kind { k=&extensionKinds[i]; break }
	}
	if k==nil { return nil,fmt.Errorf("bake: extensão desconhecida %q",kind) }
	d:=extensionData{Name:name,Type:Camelize(name),Func:lowerFirst(Camelize(name)),Label:HumanizeFull(name)}
	if kind=="enum" {
		seen:=map[string]bool{}
		for _,value:=range strings.Split(values,",") {
			value=strings.TrimSpace(value)
			if len(value)>60 || !extensionName.MatchString(value) {
				return nil,fmt.Errorf("bake: valor de enum inválido %q",value)
			}
			symbol:=Camelize(value)
			if seen[symbol] { return nil,fmt.Errorf("bake: valor de enum repetido %q",value) }
			seen[symbol]=true
			d.Cases=append(d.Cases,enumCase{Name:symbol,Value:value})
		}
	}
	dir:=k.dir
	if kind=="command_helper" { dir=commands }
	if kind=="plugin" { dir=path.Join(dir,name) }
	stem:=name+k.suffix
	steps:=[]struct{template,out string}{
		{kind+".go.tmpl",path.Join(dir,stem+".go")},
		{kind+"_test.go.tmpl",path.Join(dir,stem+"_test.go")},
	}
	switch kind {
	case "cell":
		steps=append(steps,struct{template,out string}{"cell.html.tmpl","templates/cell/"+name+".html"})
	case "mailer":
		steps=append(steps,struct{template,out string}{"mailer.html.tmpl","templates/email/html/"+name+".html"},
			struct{template,out string}{"mailer.txt.tmpl","templates/email/text/"+name+".txt"})
	}
	var files []File
	for _,step:=range steps {
		f,err:=t.file("extension/"+step.template,step.out,d)
		if err!=nil {return nil,err}
		files=append(files,f)
	}
	return files,nil
}

func extensionCommands() []console.Command {
	var commands []console.Command
	for _,kind:=range extensionKinds {
		options:=[]console.Option{dirOption,forceOption,updateOption,themeOption}
		if kind.name=="enum" {
			options=append(options,console.Option{Name:"values",Help:"Valores separados por vírgulas, em snake_case",Default:"draft,published"})
		}
		commands=append(commands,console.Command{
			Name:"bake "+kind.name,Summary:kind.summary,
			Arguments:[]console.Argument{{Name:"name",Help:"Nome em snake_case",Required:true}},
			Options:options,
			Run:func(_ context.Context,inv *console.Invocation)error{
				root:=inv.Option("dir")
				cfg,err:=projectConfig(inv,root)
				if err!=nil{return err}
				if cfg.Module=="" {return fmt.Errorf("bake: go.mod não encontrado em %s",root)}
				files,err:=cfg.TemplatesFor(root).Extension(kind.name,inv.Argument("name"),cfg.Commands,inv.Option("values"))
				if err!=nil{return err}
				return write(inv,root,cfg,files)
			},
		})
	}
	return commands
}
