package view

import (
	"bytes"
	"encoding/json"
	"html/template"
	"os"
	"testing"
)

// filterCases tem os mesmos nomes de twig-filters-fixture.php. Cada template Go
// é a forma idiomática do caso Twig correspondente.
var filterCases = map[string]string{
	"upper":          `{{"olá mundo" | upper}}`,
	"lower":          `{{"OLÁ Mundo" | lower}}`,
	"capitalize":     `{{"hello WORLD" | capitalize}}`,
	"title":          `{{"hello big world" | title}}`,
	"trim":           `{{"  meio  " | trim}}`,
	"length_string":  `{{"olá" | length}}`,
	"length_list":    `{{.list | length}}`,
	"default_empty":  `{{"" | default "n/a"}}`,
	"default_set":    `{{"x" | default "n/a"}}`,
	"join":           `{{.list | join ", "}}`,
	"first":          `{{.list | first}}`,
	"last":           `{{.list | last}}`,
	"reverse":        `{{"abc" | reverse}}`,
	"replace":        `{{"Olá NOME, bem-vindo" | replace "NOME" "Lia"}}`,
	"nl2br":          `{{"a\nb" | nl2br}}`,
	"striptags":      `{{"<p>Oi <b>você</b></p>" | striptags}}`,
	"json_encode":    `<script>var x = {{.map | json_encode}}</script>`,
	"number_format":  `{{1234.5 | number_format 2 "," "."}}`,
	"abs":            `{{-3.0 | abs}}`,
	"round":          `{{2.567 | round 2}}`,
	"escape":         `{{"<b>&</b>"}}`,
	"raw":            `{{"<b>ok</b>" | raw}}`,
	"pluralize":      `{{"person" | pluralize}}`,
	"singularize":    `{{"articles" | singularize}}`,
	"camelize":       `{{"user_profile" | camelize}}`,
	"underscore":     `{{"UserProfile" | underscore}}`,
	"humanize":       `{{"posts_tags" | humanize}}`,
	"dasherize":      `{{"UserProfile" | dasherize}}`,
	"tableize":       `{{"UserProfile" | tableize}}`,
	"classify":       `{{"user_profiles" | classify}}`,
	"variable":       `{{"user_profile" | variable}}`,
	"slug":           `{{"Olá, Mundo Novo!" | slug}}`,
	"truncate":       `{{"The quick brown fox jumps" | truncate 12}}`,
	"tail":           `{{"The quick brown fox jumps" | tail 12}}`,
	"toList":         `{{.list | toList}}`,
	"toReadableSize": `{{1536 | toReadableSize}}`,
	"toPercentage":   `{{45.678 | toPercentage}}`,
	"sprintf":        `{{sprintf "%s=%d" "n" 7}}`,
	"translate":      `{{__ "Welcome {0}" "Lia"}}`,
}

// Saídas em que o Go escapa por padrão e o TwigView do Cake não (autoescape
// desligado): o equivalente Go corresponde a {{ valor|h }} no Twig.
var escapedByDefault = map[string]string{
	"escape":      "&lt;b&gt;&amp;&lt;/b&gt;",
	"json_encode": `<script>var x = {"a":1,"b":"x"}</script>`,
}

func renderFilter(t *testing.T, source string) string {
	t.Helper()
	tpl, err := template.New("case").Funcs(Filters).Parse(source)
	if err != nil {
		t.Fatalf("%s: %v", source, err)
	}
	var out bytes.Buffer
	data := map[string]any{"list": []string{"a", "b", "c"}, "map": map[string]any{"a": 1, "b": "x"}}
	if err := tpl.Execute(&out, data); err != nil {
		t.Fatalf("%s: %v", source, err)
	}
	return out.String()
}

func TestFiltrosComoTwigView(t *testing.T) {
	expected := map[string]string{
		"upper": "OLÁ MUNDO", "lower": "olá mundo", "capitalize": "Hello world", "title": "Hello Big World",
		"trim": "meio", "length_string": "3", "length_list": "3", "default_empty": "n/a", "default_set": "x",
		"join": "a, b, c", "first": "a", "last": "c", "reverse": "cba", "replace": "Olá Lia, bem-vindo",
		"nl2br": "a<br />\nb", "striptags": "Oi você", "number_format": "1.234,50", "abs": "3", "round": "2.57",
		"raw": "<b>ok</b>", "pluralize": "people", "singularize": "article", "camelize": "UserProfile",
		"underscore": "user_profile", "humanize": "Posts Tags", "dasherize": "user-profile",
		"tableize": "user_profiles", "classify": "UserProfile", "variable": "userProfile",
		"slug": "Ola-Mundo-Novo", "truncate": "The quick...", "tail": "…n fox jumps", "toList": "a, b and c",
		"toReadableSize": "1.54 KB", "toPercentage": "45.68%", "sprintf": "n=7", "translate": "Welcome Lia",
	}
	// Com VEREDA_CAKE_TWIG_FIXTURE, os valores esperados vêm do TwigView real.
	if path := os.Getenv("VEREDA_CAKE_TWIG_FIXTURE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		expected = map[string]string{}
		if err := json.Unmarshal(data, &expected); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range expected {
		source, ok := filterCases[name]
		if !ok {
			t.Errorf("caso %s sem equivalente Go", name)
			continue
		}
		if escaped, ok := escapedByDefault[name]; ok {
			want = escaped
		}
		if got := renderFilter(t, source); got != want {
			t.Errorf("%s: Go %q, CakePHP %q", name, got, want)
		}
	}
}
