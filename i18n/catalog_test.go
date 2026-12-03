package i18n

import (
	"testing"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

func TestCatalogoUsaIdiomaPaiFallbackEDominio(t *testing.T) {
	catalog := Catalog{
		language.Portuguese: {
			"editorial": {
				"title": {Text: "Resumo editorial"},
				"count": {Plurals: map[plural.Form]string{plural.One: "%d artigo", plural.Other: "%d artigos"}},
			},
			"admin": {"title": {Text: "Administração"}},
		},
		language.AmericanEnglish: {"editorial": {"missing": {Text: "Editorial calendar"}}},
	}
	tr := Translator{Catalog: catalog, Locale: language.BrazilianPortuguese, Fallback: language.AmericanEnglish}
	if title := tr.Text("editorial", "title"); title != "Resumo editorial" {
		t.Fatalf("idioma pai = %q", title)
	}
	if title := tr.Text("admin", "title"); title != "Administração" {
		t.Fatalf("domínio = %q", title)
	}
	if title := tr.Text("editorial", "missing"); title != "Editorial calendar" {
		t.Fatalf("fallback = %q", title)
	}
	if title := tr.Text("admin", "missing"); title != "missing" {
		t.Fatalf("chave ausente = %q", title)
	}
	for count, want := range map[int]string{0: "0 artigo", 1: "1 artigo", 2: "2 artigos", 12345: "12.345 artigos"} {
		if got := tr.Count("editorial", "count", count); got != want {
			t.Errorf("plural para %d = %q, esperava %q", count, got, want)
		}
	}
}
