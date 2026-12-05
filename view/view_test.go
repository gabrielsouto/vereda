package view

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestValidacaoDeIncludesNaCompilacao(t *testing.T) {
	source := fstest.MapFS{
		"layout/default.html": {Data: []byte(`{{template "content" .}}`)},
		"page.html":           {Data: []byte(`{{define "content"}}{{if .}}{{template "element/label" .}}{{end}}{{end}}`)},
		"element/label.html":  {Data: []byte(`<p>{{.}}</p>`)},
	}
	compiled, err := New(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := compiled.Validate(); err != nil {
		t.Fatal(err)
	}
	delete(source, "element/label.html")
	compiled, err = New(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := compiled.Validate(); err == nil || !strings.Contains(err.Error(), "element/label") {
		t.Fatalf("include ausente: %v", err)
	}
}

func TestThemeCellAndBlocks(t *testing.T) {
	base := fstest.MapFS{
		"layout/default.html": {Data: []byte(`<title>{{block "title" .}}Padrão{{end}}</title>{{template "content" .}}`)},
		"page.html":           {Data: []byte(`{{define "content"}}{{template "cell/label" (cell "label")}}{{end}}`)},
		"cell/label.html":     {Data: []byte(`<span title="{{.}}">{{template "element/label" .}}</span>`)},
		"element/label.html":  {Data: []byte(`<b>{{.}}</b>`)},
	}
	wantErr := errors.New("sem dados")
	views, err := NewConfigured(base, Config{
		Themes: map[string]fs.FS{"special": fstest.MapFS{
			"page.html":          {Data: []byte(`{{define "title"}}Tema{{end}}{{define "content"}}{{template "cell/label" (cell "label")}}{{end}}`)},
			"element/label.html": {Data: []byte(`<i>{{.}}</i>`)},
		}},
		Cells: map[string]Cell{"label": NewCell(func(r *http.Request) (string, error) {
			if r.URL.Path == "/broken" {
				return "", wantErr
			}
			return r.URL.Query().Get("label"), nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	if views.Has("element/label") || views.Has("cell/label") || !views.Has("page") {
		t.Fatal("catálogo de páginas inesperado")
	}
	for _, tc := range []struct{ theme, title, tag string }{
		{"special", "Tema", "i"}, {"", "Padrão", "b"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			t.Parallel()
			var body bytes.Buffer
			r := httptest.NewRequest(http.MethodGet, "/?label=%22%3C%3E", nil)
			err := views.RenderTheme(&body, r, tc.theme, "page", nil)
			want := "<title>" + tc.title + "</title><span title=\"&#34;&lt;&gt;\"><" +
				tc.tag + ">&#34;&lt;&gt;</" + tc.tag + "></span>"
			if err != nil || body.String() != want {
				t.Fatalf("render: %q, %v", body.String(), err)
			}
		})
	}
	if err := views.Render(&bytes.Buffer{}, httptest.NewRequest(http.MethodGet, "/broken", nil), "page", nil); !errors.Is(err, wantErr) {
		t.Fatalf("erro da Cell: %v", err)
	}
	if err := views.RenderTheme(&bytes.Buffer{}, nil, "missing", "page", nil); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("tema desconhecido: %v", err)
	}
}
