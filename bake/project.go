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
		{"project/plugins.go.tmpl", "plugins.go"},
		{"project/plugins_test.go.tmpl", "plugins_test.go"},
		{"project/logging.go.tmpl", "logging.go"},
		{"project/logging_test.go.tmpl", "logging_test.go"},
		{"project/cache.go.tmpl", "cache.go"},
		{"project/cache_test.go.tmpl", "cache_test.go"},
		{"project/email.go.tmpl", "email.go"},
		{"project/email_test.go.tmpl", "email_test.go"},
		{"project/database.go.tmpl", "database.go"},
		{"project/database_test.go.tmpl", "database_test.go"},
		{"project/migrations.go.tmpl", "migrations/migrations.go"},
		{"project/seeds.go.tmpl", "seeds/seeds.go"},
		{"project/locale.go.tmpl", "locale.go"},
		{"project/locale_test.go.tmpl", "locale_test.go"},
		{"project/english.po.tmpl", "resources/locales/en_US/default.po"},
		{"project/portuguese.po.tmpl", "resources/locales/pt_BR/default.po"},
		{"project/session.go.tmpl", "session.go"},
		{"project/session_test.go.tmpl", "session_test.go"},
		{"project/startup_error_test.go.tmpl", "startup_error_test.go"},
		{"project/debugkit_test.go.tmpl", "debugkit_test.go"},
		{"project/routes.go.tmpl", "routes.go"},
		{"project/routes_test.go.tmpl", "routes_test.go"},
		{"project/helpers_test.go.tmpl", "helpers_test.go"},
		{"project/layout.html.tmpl", "templates/layout/default.html"},
		{"project/ajax.html.tmpl", "templates/layout/ajax.html"},
		{"project/error.html.tmpl", "templates/layout/error.html"},
		{"project/home.html.tmpl", "templates/Pages/home.html"},
		{"project/home_ajax.html.tmpl", "templates/Pages/home_ajax.html"},
		{"project/home_content.html.tmpl", "templates/element/home_content.html"},
		{"project/not_found.html.tmpl", "templates/Error/not_found.html"},
		{"project/http_error.html.tmpl", "templates/Error/http_error.html"},
		{"project/error500.html.tmpl", "templates/Error/error500.html"},
		{"project/email_layout.html.tmpl", "templates/layout/email/html/default.html"},
		{"project/email_layout.txt.tmpl", "templates/layout/email/text/default.txt"},
		{"project/email_message.html.tmpl", "templates/email/html/default.html"},
		{"project/email_message.txt.tmpl", "templates/email/text/default.txt"},
		{"project/app.css.tmpl", "webroot/css/app.css"},
		{"project/app.json.tmpl", "config/app.json"},
		{"project/app_local.example.json.tmpl", "config/app_local.example.json"},
		{"project/env.example.tmpl", "config/.env.example"},
		{"project/gitignore.tmpl", ".gitignore"},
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
	for _, element := range []struct{ Kind, Classes, Terminator string }{
		{"default", "message", ";"},
		{"success", "message success", ""},
		{"error", "message error", ";"},
		{"warning", "message warning", ";"},
		{"info", "message", ";"},
	} {
		file, err := t.file("project/flash.html.tmpl", "templates/element/flash/"+element.Kind+".html", element)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	schemas, err := projectSchemas()
	if err != nil {
		return nil, err
	}
	files = append(files, schemas...)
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
