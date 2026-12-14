package bake

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/console"
)

func bakeProgram(t *testing.T) *console.Program {
	t.Helper()
	program := console.New("vereda")
	if err := Register(program, CLI{}); err != nil {
		t.Fatal(err)
	}
	return program
}

func runBake(t *testing.T, program *console.Program, args ...string) (int, string) {
	t.Helper()
	var out, errs bytes.Buffer
	code := program.Execute(t.Context(), args, console.Streams{Out: &out, Err: &errs})
	return code, out.String() + errs.String()
}

func goCommand(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = dir
	// O teste não baixa nada: o módulo gerado aponta para este clone e as
	// dependências do framework já estão no cache de módulos.
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=-mod=mod", "GOWORK=off")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

// Uma pasta vazia vira um módulo que compila, passa nos próprios testes e
// executa o comando gerado; depois, um template local muda só o arquivo do
// comando e a regeneração respeita as edições.
func TestProjetoComandoTemplateLocalERegeneracao(t *testing.T) {
	if testing.Short() {
		t.Skip("compila um módulo gerado")
	}
	framework, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "minhaapp")
	program := bakeProgram(t)
	if code, out := runBake(t, program, "bake", "project", root, "--module", "example.com/minhaapp", "--replace", framework); code != console.ExitOK {
		t.Fatalf("bake project: %d\n%s", code, out)
	}
	if code, out := runBake(t, program, "bake", "project", root, "--module", "example.com/outra"); code != console.ExitError ||
		!strings.Contains(out, "não está vazia") {
		t.Fatalf("pasta ocupada aceita: %d %q", code, out)
	}
	goCommand(t, root, "mod", "tidy")
	goCommand(t, root, "vet", "./...")
	goCommand(t, root, "test", "./...")
	if out := goCommand(t, root, "run", "./cmd/minhaapp", "hello"); out != "hello: concluído.\n" {
		t.Fatalf("hello: %q", out)
	}

	// O gerador dentro do projeto, como bin/cake bake command.
	if out := goCommand(t, root, "tool", "vereda", "bake", "command", "report daily"); !strings.Contains(out, "criado      cmd/minhaapp/report_daily.go") {
		t.Fatalf("bake command: %q", out)
	}
	if out := goCommand(t, root, "run", "./cmd/minhaapp", "report", "daily"); out != "report daily: concluído.\n" {
		t.Fatalf("report daily: %q", out)
	}

	// Template local: só o arquivo do comando muda; o teste vem do embutido.
	local := filepath.Join(root, "bake", "templates", "command")
	original, err := embedded.ReadFile("templates/command/command.go.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	custom := strings.Replace(string(original), `Summary: "Executa [[.Name]].",`, `Summary: "Comando local [[.Name]].",`, 1)
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "command.go.tmpl"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := runBake(t, program, "bake", "command", "report weekly", "--dir", root); code != console.ExitOK {
		t.Fatalf("report weekly: %d %s", code, out)
	}
	weekly := readFile(t, root, "cmd/minhaapp/report_weekly.go")
	daily := readFile(t, root, "cmd/minhaapp/report_daily.go")
	weeklyTest := readFile(t, root, "cmd/minhaapp/report_weekly_test.go")
	if !strings.Contains(weekly, `"Comando local report weekly."`) || strings.Contains(daily, "Comando local") ||
		strings.Contains(weeklyTest, "Comando local") {
		t.Fatalf("template local aplicado fora do arquivo escolhido:\n%s", weekly)
	}
	goCommand(t, root, "test", "./cmd/...")

	// Regeneração: com o template local, report daily mudaria. O arquivo
	// editado fica em skip e update; o teste não editado é regravado em update.
	edited := daily + "\n// ajuste manual\n"
	writeFile(t, root, "cmd/minhaapp/report_daily.go", edited)
	testFile := "cmd/minhaapp/report_daily_test.go"
	writeFile(t, root, filepath.Join("bake", "templates", "command", "command_test.go.tmpl"),
		strings.Replace(mustEmbedded(t, "templates/command/command_test.go.tmpl"), "package main", "package main\n\n// teste regenerado", 1))
	for _, tc := range []struct {
		args          []string
		code          int
		daily, tested string
	}{
		{nil, console.ExitOK, "mantido", "mantido"},
		{[]string{"--update"}, console.ExitOK, "editado", "atualizado"},
		{[]string{"--force", "--update"}, console.ExitError, "", ""},
		{[]string{"--force"}, console.ExitOK, "sobrescrito", "inalterado"},
	} {
		args := append([]string{"bake", "command", "report daily", "--dir", root}, tc.args...)
		code, out := runBake(t, program, args...)
		if code != tc.code {
			t.Fatalf("%v: código %d\n%s", tc.args, code, out)
		}
		if tc.daily != "" && (!strings.Contains(out, tc.daily+" ") || !strings.Contains(out, tc.tested+" ")) {
			t.Fatalf("%v: esperava %s e %s\n%s", tc.args, tc.daily, tc.tested, out)
		}
		switch tc.daily {
		case "mantido", "editado":
			if readFile(t, root, "cmd/minhaapp/report_daily.go") != edited {
				t.Fatalf("%v sobrescreveu o arquivo editado", tc.args)
			}
		case "sobrescrito":
			if strings.Contains(readFile(t, root, "cmd/minhaapp/report_daily.go"), "ajuste manual") {
				t.Fatal("--force manteve a edição")
			}
		}
	}
	if !strings.Contains(readFile(t, root, testFile), "// teste regenerado") {
		t.Fatal("--update não regravou o teste sem edição")
	}
	goCommand(t, root, "test", "./...")

	bakeTablesInProject(t, root)
}

// bakeTablesInProject cria uma tabela por migration e usa o bake da própria
// aplicação, como o bin/cake bake: lista, partes isoladas, all e a fixture,
// com o CRUD gerado passando nos testes contra o SQLite.
func bakeTablesInProject(t *testing.T, root string) {
	writeFile(t, root, "migrations/20260101000001_create_tags.go", `package migrations

import "github.com/gabrielsouto/vereda/migrate"

func init() {
	Register(func(d migrate.Dialect) migrate.Migration {
		return migrate.Migration{Version: 20260101000001, Name: "CreateTags", Up: []string{
			"CREATE TABLE tags (id INTEGER PRIMARY KEY, title VARCHAR(40) NOT NULL, notes TEXT, featured BOOLEAN NOT NULL DEFAULT 0, position INTEGER, published DATE, created DATETIME, modified DATETIME)",
			"CREATE TABLE tag_links (tag_id INTEGER NOT NULL, url VARCHAR(200) NOT NULL)",
		}, Down: []string{"DROP TABLE tag_links", "DROP TABLE tags"}}
	})
}
`)
	t.Setenv("APP_DB_DRIVER", "sqlite")
	t.Setenv("APP_DB_DSN", "file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "dev.db")))
	goCommand(t, root, "run", ".", "migrations", "migrate")
	if out := goCommand(t, root, "run", ".", "bake", "model"); !strings.Contains(out, "- tags\n") ||
		strings.Contains(out, "vereda_") {
		t.Fatalf("lista de tabelas: %q", out)
	}
	out := goCommand(t, root, "run", ".", "bake", "model", "tags")
	if !strings.Contains(out, "criado      model/table/tags.go") || strings.Contains(out, "controller/") {
		t.Fatalf("bake model: %q", out)
	}
	out = goCommand(t, root, "run", ".", "bake", "fixture", "tags", "--count", "2")
	fixture := readFile(t, root, "fixture/tags.go")
	if !strings.Contains(out, "criado      fixture/tags.go") || strings.Count(fixture, `{Name: "id", Value:`) != 2 ||
		!strings.Contains(fixture, `"Lorem ipsum dolor sit amet"`) || !strings.Contains(fixture, "aliquet feugiat") ||
		!strings.Contains(fixture, `Code generated by "bake fixture tags"`) {
		t.Fatalf("bake fixture: %q\n%s", out, fixture)
	}
	out = goCommand(t, root, "run", ".", "bake", "all", "--everything")
	for _, want := range []string{"mantido     model/table/tags.go", "criado      controller/tags.go", "criado      routes_tags.go",
		"criado      templates/Tags/edit.html", "criado      tags_baked_test.go", "ignorada    tag_links"} {
		if !strings.Contains(out, want) {
			t.Fatalf("bake all --everything sem %q:\n%s", want, out)
		}
	}
	// A fixture gerada insere no banco de verdade.
	writeFile(t, root, "fixture_tags_test.go", `package main

import (
	"context"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/testsuite"

	"example.com/minhaapp/fixture"
)

func TestFixtureTags(t *testing.T) {
	_, db := bakedApp(t)
	err := testsuite.WithFixtures(t.Context(), db, []testsuite.Fixture{fixture.Tags(orm.SQLite)}, func(ctx context.Context, q orm.Queryer) error {
		rows, err := q.QueryContext(ctx, "SELECT COUNT(*) FROM tags WHERE title = 'Lorem ipsum dolor sit amet' AND notes LIKE 'Lorem ipsum dolor sit amet, aliquet%' AND featured AND created LIKE '20%'")
		if err != nil {
			return err
		}
		defer rows.Close()
		var n int
		for rows.Next() {
			if err := rows.Scan(&n); err != nil {
				return err
			}
		}
		if n != 2 {
			t.Errorf("fixture inseriu %d linhas", n)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
}
`)
	goCommand(t, root, "vet", "./...")
	if out := goCommand(t, root, "test", "-run", "TestTagsBaked|TestFixtureTags", "-v", "."); !strings.Contains(out, "--- PASS: TestTagsBaked") ||
		!strings.Contains(out, "--- PASS: TestFixtureTags") {
		t.Fatalf("testes gerados:\n%s", out)
	}
}

func TestConfiguracaoECaminhosInvalidos(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/x\n")
	writeFile(t, root, ConfigFile, `{"existing": "sempre"}`)
	if _, err := LoadConfig(root); err == nil {
		t.Fatal("aceitou existing inválido")
	}
	writeFile(t, root, ConfigFile, `{"templates": "../fora"}`)
	if _, err := LoadConfig(root); err == nil {
		t.Fatal("aceitou pasta fora do projeto")
	}
	writeFile(t, root, ConfigFile, `{"commands": "cmd/x", "desconhecido": 1}`)
	if _, err := LoadConfig(root); err == nil {
		t.Fatal("aceitou campo desconhecido")
	}
	writeFile(t, root, ConfigFile, `{"commands": "cmd/x"}`)
	cfg, err := LoadConfig(root)
	if err != nil || cfg.Module != "example.com/x" || cfg.Commands != "cmd/x" || cfg.Existing != Skip {
		t.Fatalf("configuração: %+v %v", cfg, err)
	}
	if _, err := (Writer{Root: root}).Write([]File{{Path: "../fora.go"}}); err == nil {
		t.Fatal("gravou fora do projeto")
	}
	for _, name := range []string{"", "help", "Report", "report_daily", "ok help"} {
		if _, err := (Templates{}).Command("cmd/x", name); err == nil {
			t.Errorf("aceitou comando %q", name)
		}
	}
	if _, err := (Templates{}).Project(ProjectOptions{Module: "Exemplo Inválido"}); err == nil {
		t.Fatal("aceitou módulo inválido")
	}
	if code, _ := runBake(t, bakeProgram(t), "bake", "project", filepath.Join(root, "nova")); code != console.ExitError {
		t.Fatal("bake project sem --module")
	}
	if code, _ := runBake(t, bakeProgram(t), "bake", "all", "tags"); code != console.ExitUsage {
		t.Fatal("bake all sem Introspect deveria ser desconhecido")
	}
}

func readFile(t *testing.T, root, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustEmbedded(t *testing.T, name string) string {
	t.Helper()
	content, err := embedded.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
