package view

import (
	"encoding/json"
	"html/template"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// cakeControls é a saída do FormHelper do CakePHP 5.4 para os campos que o
// bake gera com control(), capturada por reference/cake-standard/
// bake-controls-fixture.php e já normalizada por normalizeControl.
var cakeControls = map[string]map[string]string{
	"empty": {
		"title":    `<div class="input text required"><label for="title">Title</label><input id="title" maxlength="40" name="title" required="required" type="text"></div>`,
		"subtitle": `<div class="input text"><label for="subtitle">Subtitle</label><input id="subtitle" maxlength="100" name="subtitle" type="text"></div>`,
		"notes":    `<div class="input textarea"><label for="notes">Notes</label><textarea id="notes" name="notes" rows="5"></textarea></div>`,
		"body":     `<div class="input textarea required"><label for="body">Body</label><textarea id="body" name="body" required="required" rows="5"></textarea></div>`,
		"featured": `<div class="input checkbox"><input name="featured" type="hidden" value="0"><label for="featured"><input id="featured" name="featured" type="checkbox" value="1">Featured</label></div>`,
		"position": `<div class="input number"><label for="position">Position</label><input id="position" name="position" type="number"></div>`,
		"rank":     `<div class="input number required"><label for="rank">Rank</label><input id="rank" name="rank" required="required" type="number"></div>`,
	},
	"filled": {
		"title":    `<div class="input text required"><label for="title">Title</label><input id="title" maxlength="40" name="title" required="required" type="text" value="Pauta"></div>`,
		"subtitle": `<div class="input text"><label for="subtitle">Subtitle</label><input id="subtitle" maxlength="100" name="subtitle" type="text" value="Sub"></div>`,
		"notes":    `<div class="input textarea"><label for="notes">Notes</label><textarea id="notes" name="notes" rows="5">Nota &lt;b&gt;</textarea></div>`,
		"body":     `<div class="input textarea required"><label for="body">Body</label><textarea id="body" name="body" required="required" rows="5">Corpo</textarea></div>`,
		"featured": `<div class="input checkbox"><input name="featured" type="hidden" value="0"><label for="featured"><input checked="checked" id="featured" name="featured" type="checkbox" value="1">Featured</label></div>`,
		"position": `<div class="input number"><label for="position">Position</label><input id="position" name="position" type="number" value="3"></div>`,
		"rank":     `<div class="input number required"><label for="rank">Rank</label><input id="rank" name="rank" required="required" type="number" value="2"></div>`,
	},
}

var (
	controlTag  = regexp.MustCompile(`<(/?)([a-z]+)([^>]*)>`)
	controlAttr = regexp.MustCompile(`([a-z][a-z-]*)="([^"]*)"`)
	// keptAttrs são os atributos que definem o campo. Os de validação no
	// navegador (data-validity-message, oninvalid, oninput) são JavaScript
	// inline que o Vereda não gera: o required nativo continua.
	keptAttrs = []string{"checked", "class", "for", "id", "maxlength", "name", "required", "rows", "type", "value"}
)

// normalizeControl ordena os atributos e descarta os que não definem o campo
// e o value vazio, que o Cake omite.
func normalizeControl(html string) string {
	return controlTag.ReplaceAllStringFunc(html, func(tag string) string {
		m := controlTag.FindStringSubmatch(tag)
		var attrs []string
		for _, a := range controlAttr.FindAllStringSubmatch(m[3], -1) {
			if slices.Contains(keptAttrs, a[1]) && (a[1] != "value" || a[2] != "" || m[2] == "input" && strings.Contains(m[3], `type="hidden"`)) {
				attrs = append(attrs, a[1]+`="`+a[2]+`"`)
			}
		}
		slices.Sort(attrs)
		if len(attrs) == 0 {
			return "<" + m[1] + m[2] + ">"
		}
		return "<" + m[1] + m[2] + " " + strings.Join(attrs, " ") + ">"
	})
}

func veredaControls(values url.Values) map[string]template.HTML {
	f := formHelper(FormData{Values: values})
	return map[string]template.HTML{
		"title":    f.Text("title", "Title", 40),
		"subtitle": f.OptionalText("subtitle", "Subtitle", 100),
		"notes":    f.Textarea("notes", "Notes", false),
		"body":     f.Textarea("body", "Body", true),
		"featured": f.Checkbox("featured", "Featured"),
		"position": f.Number("position", "Position", false),
		"rank":     f.Number("rank", "Rank", true),
	}
}

// TestControlesDoBakeComoCake confere os campos que o bake gera para cada
// tipo de coluna. Com VEREDA_CAKE_PHP e VEREDA_CAKE_APP, a saída esperada
// vem do FormHelper do Cake na hora.
func TestControlesDoBakeComoCake(t *testing.T) {
	expected := cakeControls
	if php, app := os.Getenv("VEREDA_CAKE_PHP"), os.Getenv("VEREDA_CAKE_APP"); php != "" {
		fixture, err := filepath.Abs(filepath.Join("..", "reference", "cake-standard", "bake-controls-fixture.php"))
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), php, fixture)
		cmd.Dir = app
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("fixture do Cake: %v\n%s", err, out)
		}
		var live map[string]map[string]string
		if err := json.Unmarshal(out, &live); err != nil {
			t.Fatal(err)
		}
		for _, fields := range live {
			for name, html := range fields {
				fields[name] = normalizeControl(html)
			}
		}
		expected = live
	}
	cases := map[string]url.Values{
		"empty": {},
		"filled": {"title": {"Pauta"}, "subtitle": {"Sub"}, "notes": {"Nota <b>"}, "body": {"Corpo"},
			"featured": {"1"}, "position": {"3"}, "rank": {"2"}},
	}
	for name, values := range cases {
		got := veredaControls(values)
		for field, want := range expected[name] {
			if g := normalizeControl(string(got[field])); g != want {
				t.Errorf("%s/%s:\nVereda %s\nCake   %s", name, field, g, want)
			}
		}
	}
	// Com erro, o checkbox ganha a classe error e a mensagem, como os demais.
	f := formHelper(FormData{Values: url.Values{"featured": {"x"}}, Errors: map[string]map[string]string{"featured": {"boolean": "Informe um valor booleano"}}})
	if html := string(f.Checkbox("featured", "Featured")); !strings.Contains(html, `class="input checkbox error"`) ||
		!strings.Contains(html, `<div class="error-message" id="featured-error">Informe um valor booleano</div>`) {
		t.Fatalf("checkbox com erro: %s", html)
	}
}
