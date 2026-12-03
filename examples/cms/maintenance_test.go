package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/i18n"
)

func TestConsoleDeManutencaoDoCMS(t *testing.T) {
	t.Setenv("CMS_SQLSERVER_DSN", "")
	t.Setenv("CMS_MYSQL_DSN", "")
	dir := t.TempDir()
	t.Setenv("CMS_CACHE_DIR", filepath.Join(dir, "cache"))
	program, err := maintenance()
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := program.Execute(t.Context(), args, console.Streams{In: strings.NewReader(""), Out: &out, Err: &errs})
		return code, out.String(), errs.String()
	}

	// Rotas: o escopo admin e as rotas do ServeMux público, que vem antes.
	code, out, errs := run("routes", "list", "--prefix", "admin:", "--sort")
	if code != console.ExitOK || strings.Count(out, "\n") != 4 || !strings.Contains(out, "admin:home ") {
		t.Fatalf("routes list: %d %q %q", code, out, errs)
	}
	for target, want := range map[string]string{
		"/admin/articles/primeira-pauta": `admin:articles:view  /admin/articles/{slug}  {"slug":"primeira-pauta"}`,
		"/portal/catalogo/10.json":       `catalog:json  /portal/catalogo/{id}.json  {"id":"10"}`,
		"/api/articles/10/tags/1":        `{"article_id":"10","id":"1"}`,
	} {
		if code, out, errs := run("routes", "check", target); code != console.ExitOK || !strings.Contains(out, want) {
			t.Errorf("check %s: %d %q %q", target, code, out, errs)
		}
	}
	if code, _, _ := run("routes", "check", "/nao/existe"); code != console.ExitError {
		t.Fatalf("rota inexistente deveria terminar com 1: %d", code)
	}

	// Cache de esquema em arquivos: build grava uma entrada por tabela.
	code, out, errs = run("schema_cache", "build", "--verbose")
	if code != console.ExitOK || !strings.Contains(out, "Cached `articles`") || !strings.HasSuffix(out, "Cache build complete\n") {
		t.Fatalf("schema_cache build: %d %q %q", code, out, errs)
	}
	files := func() int {
		matches, _ := filepath.Glob(filepath.Join(dir, "cache", "schema_default_*"))
		return len(matches)
	}
	if built := strings.Count(out, "Cached "); built < 5 || files() != built {
		t.Fatalf("%d tabelas no comando e %d arquivos", built, files())
	}
	before := files()
	if code, out, _ := run("schema_cache", "clear", "articles"); code != console.ExitOK || out != "Cache clear complete\n" || files() != before-1 {
		t.Fatalf("clear de uma tabela: %d %q, %d arquivos", code, out, files())
	}
	if code, _, _ := run("schema_cache", "clear"); code != console.ExitOK || files() != 0 {
		t.Fatalf("clear geral deixou %d arquivos", files())
	}
	if code, _, errs := run("schema_cache", "build", "inexistente"); code != console.ExitError || errs == "" {
		t.Fatalf("tabela inexistente: %d %q", code, errs)
	}
	if code, out, _ := run("cache", "list"); code != console.ExitOK || out != "- _vereda_model_\n- catalog\n" {
		t.Fatalf("cache list: %q", out)
	}

	// Extração das mensagens do próprio CMS.
	output := filepath.Join(dir, "locales")
	if code, out, errs := run("i18n", "extract", "--paths", ".", "--output", output); code != console.ExitOK {
		t.Fatalf("i18n extract: %d %q %q", code, out, errs)
	}
	data, err := os.Open(filepath.Join(output, "editorial.pot"))
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	pot, err := i18n.ParsePO(data)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range pot.Entries {
		ids = append(ids, e.ID+"|"+e.Plural)
	}
	if strings.Join(ids, ",") != "%d article|%d articles,calendar|,title|" {
		t.Fatalf("editorial.pot: %v", ids)
	}
}
