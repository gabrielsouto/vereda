package command_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/command"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/web"
)

type run func(stdin string, args ...string) (int, string, string)

func program(t *testing.T, register func(*console.Program) error) run {
	t.Helper()
	app := console.New("app")
	if err := register(app); err != nil {
		t.Fatal(err)
	}
	return func(stdin string, args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := app.Execute(t.Context(), args, console.Streams{In: strings.NewReader(stdin), Out: &out, Err: &errs})
		return code, out.String(), errs.String()
	}
}

func TestRotasDoEscopoEConferencia(t *testing.T) {
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	outer, inner := http.NewServeMux(), http.NewServeMux()
	web.NewRouter(outer).Scope("/diagnostics", "diagnostics:").Handle("result", "GET /{scenario}", ok)
	outer.Handle("/", inner)
	router := web.NewRouter(inner)
	router.Handle("articles:view", "GET /articles/{slug}", ok)
	admin := router.Prefix("Admin").Scope("/articles", "articles:")
	admin.Handle("index", "GET /", ok)
	admin.Handle("view", "GET /{slug}", ok)
	built := 0
	exec := program(t, func(app *console.Program) error {
		return command.Routes(app, func() ([]*http.ServeMux, error) { built++; return []*http.ServeMux{outer, inner}, nil })
	})
	if code, out, _ := exec("", "help"); code != console.ExitOK || !strings.Contains(out, "routes") || built != 0 {
		t.Fatalf("a ajuda não deveria montar as rotas: %d %q %d", code, out, built)
	}

	code, out, errs := exec("", "routes", "list", "--prefix", "admin:", "--sort")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != console.ExitOK || len(lines) != 3 || !strings.HasPrefix(lines[1], "admin:articles:index  /admin/articles ") ||
		!strings.HasPrefix(lines[2], "admin:articles:view   /admin/articles/{slug}") || !strings.HasSuffix(lines[2], "GET") {
		t.Fatalf("routes list: %d %q %q", code, out, errs)
	}
	if code, out, _ := exec("", "routes", "list"); code != console.ExitOK || !strings.Contains(out, "diagnostics:result") || !strings.Contains(out, "articles:view ") {
		t.Fatalf("lista completa: %q", out)
	}
	for target, want := range map[string]string{
		"/admin/articles/pauta":    `admin:articles:view  /admin/articles/{slug}  {"slug":"pauta"}`,
		"/diagnostics/logging":     `diagnostics:result  /diagnostics/{scenario}  {"scenario":"logging"}`,
		"/articles/primeira-pauta": `articles:view  /articles/{slug}  {"slug":"primeira-pauta"}`,
	} {
		code, out, errs := exec("", "routes", "check", target)
		if code != console.ExitOK || !strings.Contains(out, want) {
			t.Errorf("check %s: %d %q %q", target, code, out, errs)
		}
	}
	if code, out, errs := exec("", "routes", "check", "/admin/articles/pauta", "--method", "post"); code != console.ExitError || out != "" || !strings.Contains(errs, "nenhuma rota") {
		t.Fatalf("POST sem rota: %d %q %q", code, out, errs)
	}
	if code, _, _ := exec("", "routes", "check"); code != console.ExitUsage {
		t.Fatalf("sem endereço deveria ser erro de uso: %d", code)
	}
}

func TestComandosDeCache(t *testing.T) {
	store := &cache.Memory{}
	catalog := &cache.Cache{Name: "catalog", Store: store, Prefix: "cms_", Groups: []string{"articles"}}
	other := &cache.Cache{Name: "_vereda_model_", Store: store, Prefix: "schema_"}
	exec := program(t, func(app *console.Program) error {
		return command.Cache(app, func() (*cache.Registry, error) {
			r := &cache.Registry{}
			if err := r.Add(catalog); err != nil {
				return nil, err
			}
			return r, r.Add(other)
		})
	})
	ctx := context.Background()
	write := func() {
		t.Helper()
		if err := catalog.Write(ctx, "lista", "a"); err != nil {
			t.Fatal(err)
		}
		if err := other.Write(ctx, "default_articles", "b"); err != nil {
			t.Fatal(err)
		}
	}
	has := func(c *cache.Cache, key string) bool {
		var value string
		found, err := c.Read(ctx, key, &value)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	if code, out, _ := exec("", "cache", "list"); code != 0 || out != "- _vereda_model_\n- catalog\n" {
		t.Fatalf("cache list: %q", out)
	}
	write()
	if code, out, _ := exec("", "cache", "clear", "catalog"); code != 0 || out != "Cleared catalog cache\n" || has(catalog, "lista") || !has(other, "default_articles") {
		t.Fatalf("cache clear: %d %q", code, out)
	}
	write()
	if code, out, _ := exec("", "cache", "clear_group", "articles", "catalog"); code != 0 || out != "Group articles cleared in catalog\n" || has(catalog, "lista") || !has(other, "default_articles") {
		t.Fatalf("clear_group: %d %q", code, out)
	}
	write()
	if code, _, _ := exec("", "cache", "clear_all"); code != 0 || has(catalog, "lista") || has(other, "default_articles") {
		t.Fatalf("clear_all: %d", code)
	}
	for _, args := range [][]string{
		{"cache", "clear", "inexistente"},
		{"cache", "clear_group", "inexistente"},
		{"cache", "clear_group", "articles", "_vereda_model_"},
		{"cache", "clear_group", "articles", "inexistente"},
	} {
		if code, out, errs := exec("", args...); code != console.ExitError || out != "" || errs == "" {
			t.Errorf("%v deveria falhar com código 1: %d %q %q", args, code, out, errs)
		}
	}
}

func TestExtracaoDeMensagens(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	output := filepath.Join(dir, "locales")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	source := func(extra string) {
		t.Helper()
		code := "package app\n\nimport \"github.com/gabrielsouto/vereda/i18n\"\n\nfunc f(t i18n.Translator) []string {\n\treturn []string{t.Text(\"editorial\", \"title\")" + extra + "}\n}\n"
		if err := os.WriteFile(filepath.Join(src, "app.go"), []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	exec := program(t, command.I18nExtract)
	pot := func() string {
		data, err := os.ReadFile(filepath.Join(output, "editorial.pot"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	source("")
	if code, out, errs := exec("", "i18n", "extract", "--paths", src, "--output", output); code != 0 || !strings.Contains(out, "(1 mensagens)") {
		t.Fatalf("extract: %d %q %q", code, out, errs)
	}
	if !strings.Contains(pot(), "msgid \"title\"") || !strings.Contains(pot(), filepath.ToSlash(src)+"/app.go:6") {
		t.Fatalf("pot:\n%s", pot())
	}
	source(`, t.Text("editorial", "Nova pauta")`)
	if code, out, _ := exec("n\n", "i18n", "extract", "--paths", src, "--output", output); code != 0 || !strings.Contains(out, "Ignorado:") || strings.Contains(pot(), "Nova pauta") {
		t.Fatalf("sem confirmação o arquivo deveria ficar: %d %q", code, out)
	}
	if code, _, _ := exec("y\n", "i18n", "extract", "--paths", src, "--output", output); code != 0 || !strings.Contains(pot(), "Nova pauta") {
		t.Fatalf("com confirmação o arquivo deveria mudar:\n%s", pot())
	}
	source("")
	if code, _, _ := exec("", "i18n", "extract", "--paths", src, "--output", output, "--overwrite"); code != 0 || strings.Contains(pot(), "Nova pauta") {
		t.Fatalf("--overwrite deveria regravar:\n%s", pot())
	}
	if code, out, errs := exec("", "i18n", "extract", "--paths", filepath.Join(dir, "nada"), "--output", output); code != console.ExitError || out != "" || !strings.Contains(errs, "não existe") {
		t.Fatalf("pasta inexistente: %d %q %q", code, out, errs)
	}
}
