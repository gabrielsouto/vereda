package bake

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ProjectOptions descreve um projeto novo, como o composer create-project
// cakephp/app. Module é obrigatório; os demais têm padrão.
type ProjectOptions struct {
	Module string // example.com/minhaapp
	// Name é o nome do executável de console, em cmd/<Name>. O padrão é o
	// último segmento do módulo.
	Name string
	// Replace aponta o framework para um clone local, com uma diretiva
	// replace no go.mod. Vazio, o go mod tidy busca a versão publicada.
	Replace string
}

var (
	modulePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._~-]*(/[a-zA-Z0-9._~-]+)*$`)
	programPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	commandWord    = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

type projectData struct {
	Module, Name, Replace string
	ReplacePath           string // Replace com barras e entre aspas, aceito pelo go.mod
	Commands              string
}

// Project gera a estrutura de uma aplicação: go.mod, servidor HTTP com rota e
// teste, configuração em camadas, o executável de console com o comando
// hello e o vereda-bake.json com as preferências do gerador.
func (t Templates) Project(o ProjectOptions) ([]File, error) {
	if !modulePattern.MatchString(o.Module) {
		return nil, fmt.Errorf("bake: caminho de módulo inválido %q", o.Module)
	}
	if o.Name == "" {
		o.Name = path.Base(o.Module)
	}
	if !programPattern.MatchString(o.Name) {
		return nil, fmt.Errorf("bake: nome de programa inválido %q; use minúsculas, dígitos e hífen", o.Name)
	}
	d := projectData{Module: o.Module, Name: o.Name, Replace: o.Replace, Commands: "cmd/" + o.Name}
	if o.Replace != "" {
		d.ReplacePath = strconv.Quote(filepath.ToSlash(o.Replace))
	}
	steps := []struct{ tmpl, out string }{
		{"project/go.mod.tmpl", "go.mod"},
		{"project/main.go.tmpl", "main.go"},
		{"project/config.go.tmpl", "config.go"},
		{"project/routes.go.tmpl", "routes.go"},
		{"project/routes_test.go.tmpl", "routes_test.go"},
		{"project/app.json.tmpl", "config/app.json"},
		{"project/bake.json.tmpl", ConfigFile},
		{"project/console.go.tmpl", path.Join(d.Commands, "main.go")},
		{"project/README.md.tmpl", "README.md"},
	}
	var files []File
	for _, s := range steps {
		f, err := t.file(s.tmpl, s.out, d)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	hello, err := t.Command(d.Commands, "hello")
	if err != nil {
		return nil, err
	}
	return append(files, hello...), nil
}

type commandData struct {
	Name, Func, Test, File string
	Words                  []string
}

// Command gera um comando de console e seu teste na pasta dos comandos, como
// o bin/cake bake command. Um nome com espaços cria um subcomando: "report
// daily" gera report_daily.go e é chamado como "<programa> report daily".
func (t Templates) Command(dir, name string) ([]File, error) {
	words := strings.Fields(name)
	if len(words) == 0 {
		return nil, fmt.Errorf("bake: informe o nome do comando")
	}
	for _, w := range words {
		if !commandWord.MatchString(w) || w == "help" || w == "completion" {
			return nil, fmt.Errorf("bake: nome de comando inválido %q", name)
		}
	}
	file := strings.ReplaceAll(strings.Join(words, "_"), "-", "_")
	d := commandData{Name: strings.Join(words, " "), Words: words, File: file,
		Func: lowerFirst(Camelize(file)) + "Command", Test: "Test" + Camelize(file) + "Command"}
	var files []File
	for _, s := range []struct{ tmpl, out string }{
		{"command/command.go.tmpl", path.Join(dir, file+".go")},
		{"command/command_test.go.tmpl", path.Join(dir, file+"_test.go")},
	} {
		f, err := t.file(s.tmpl, s.out, d)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
