package i18n_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gabrielsouto/vereda/i18n"
	"golang.org/x/text/language"
)

const sourceGo = `package resumo

import "github.com/gabrielsouto/vereda/i18n"

func resumo(t i18n.Translator, n int) []string {
	return []string{
		t.Text("editorial", "title"),
		t.Plural("editorial", "%d article", "%d articles", n),
		t.Text("editorial", "title"),
		t.Text("default", "Linha com \"aspas\"\ne quebra"),
		t.Count("editorial", "draft", n),
		t.Text("editorial", variavel),
	}
}
`

const otherImport = `package outro

import "strings"

func x(b strings.Builder) string { return b.Text("editorial", "ignorado") }
`

func TestExtraiMensagensDoCodigoGo(t *testing.T) {
	fsys := fstest.MapFS{
		"app/resumo.go":           {Data: []byte(sourceGo)},
		"app/outro.go":            {Data: []byte(otherImport)},
		"app/resumo_test.go":      {Data: []byte(strings.Replace(sourceGo, "title", "teste", 1))},
		"app/testdata/x.go":       {Data: []byte(strings.Replace(sourceGo, "title", "testdata", 1))},
		"vendor/lib/lib.go":       {Data: []byte(strings.Replace(sourceGo, "title", "vendor", 1))},
		"app/templates/page.html": {Data: []byte(`{{ .T.Text "editorial" "template" }}`)},
	}
	domains, err := i18n.Extract(fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(domains) != 2 {
		t.Fatalf("domínios %v", domains)
	}
	got := domains["editorial"].Entries
	want := []i18n.Entry{
		{ID: "%d article", Plural: "%d articles", References: []string{"app/resumo.go:8"}},
		{ID: "draft", Plural: "draft", References: []string{"app/resumo.go:11"}},
		{ID: "title", References: []string{"app/resumo.go:7", "app/resumo.go:9"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("editorial:\n%+v\nesperava\n%+v", got, want)
	}
	if entries := domains["default"].Entries; len(entries) != 1 || entries[0].ID != "Linha com \"aspas\"\ne quebra" {
		t.Fatalf("default: %+v", entries)
	}

	var pot bytes.Buffer
	if _, err := domains["editorial"].WriteTo(&pot); err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"#: app/resumo.go:8\nmsgid \"%d article\"\nmsgid_plural \"%d articles\"\nmsgstr[0] \"\"\nmsgstr[1] \"\"\n",
		"#: app/resumo.go:7\n#: app/resumo.go:9\nmsgid \"title\"\nmsgstr \"\"\n",
	} {
		if !strings.Contains(pot.String(), fragment) {
			t.Errorf("faltou %q em\n%s", fragment, pot.String())
		}
	}
	back, err := i18n.ParsePO(&pot)
	if err != nil {
		t.Fatal(err)
	}
	for i := range back.Entries {
		if e := back.Entries[i]; e.Plural != "" && reflect.DeepEqual(e.StrPlural, []string{"", ""}) {
			back.Entries[i].StrPlural = nil // o .pot traz as duas formas vazias
		}
	}
	if !reflect.DeepEqual(back.Entries, want) || !strings.Contains(back.Header, "Content-Type: text/plain; charset=UTF-8") {
		t.Fatalf("ida e volta:\n%+v\n%q", back.Entries, back.Header)
	}
}

const ptBR = `# Tradução de teste
msgid ""
msgstr ""
"Language: pt_BR\n"
"Plural-Forms: nplurals=2; plural=(n > 1);\n"

#: src/Controller/EditorialSummaryController.php:65
msgid "title"
msgstr "Resumo "
"editorial"

msgid "%d article"
msgid_plural "%d articles"
msgstr[0] "%d artigo"
msgstr[1] "%d artigos"

msgctxt "menu"
msgid "title"
msgstr "Título"

msgid "calendar"
msgstr ""

#~ msgid "antigo"
#~ msgstr "obsoleto"
`

func TestCatalogoCarregadoDeArquivoPO(t *testing.T) {
	file, err := i18n.ParsePO(strings.NewReader(ptBR))
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Entries) != 4 || !strings.Contains(file.Header, "nplurals=2") {
		t.Fatalf("arquivo %+v", file)
	}
	if e, ok := file.Find("", "title"); !ok || e.Str != "Resumo editorial" || e.References[0] != "src/Controller/EditorialSummaryController.php:65" {
		t.Fatalf("entrada title: %+v", e)
	}
	catalog := i18n.Catalog{}
	if err := catalog.AddFile(language.Portuguese, "editorial", file); err != nil {
		t.Fatal(err)
	}
	pt := i18n.Translator{Catalog: catalog, Locale: language.BrazilianPortuguese, Fallback: language.AmericanEnglish}
	en := i18n.Translator{Catalog: catalog, Locale: language.AmericanEnglish, Fallback: language.AmericanEnglish}
	for got, want := range map[string]string{
		pt.Text("editorial", "title"):                           "Resumo editorial",
		pt.Text("editorial", "menu\x04title"):                   "Título",
		pt.Plural("editorial", "%d article", "%d articles", 1):  "1 artigo",
		pt.Plural("editorial", "%d article", "%d articles", 3):  "3 artigos",
		pt.Text("editorial", "calendar"):                        "calendar",
		en.Plural("editorial", "%d article", "%d articles", 1):  "1 article",
		en.Plural("editorial", "%d article", "%d articles", 12): "12 articles",
	} {
		if got != want {
			t.Errorf("%q, esperava %q", got, want)
		}
	}
	if _, err := i18n.ParsePO(strings.NewReader("msgid \"x\"\nmsgstr[1] \"y\"\n")); err == nil {
		t.Fatal("índice de plural fora de ordem deveria falhar")
	}
}
