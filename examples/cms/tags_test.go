package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
)

func tagTitles(tags []entity.Tag) []string {
	out := []string{}
	for _, t := range tags {
		out = append(out, t.Title)
	}
	return out
}

func getArticle(t *testing.T, h http.Handler, slug string) entity.Article {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, jsonRequest("/articles/"+slug))
	var a entity.Article
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &a) != nil {
		t.Fatalf("GET /articles/%s: %d %s", slug, w.Code, w.Body)
	}
	return a
}

func TestTagsNaCriacao(t *testing.T) {
	_, h := newForm(t)
	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(
		`{"title":"Ideias para a feira","user_id":7,"tag_string":"Go, novas ideias, go, , feira"}`))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 201 {
		t.Fatalf("POST: %d %s", w.Code, w.Body)
	}
	// "Go" reaproveita a tag "go"; a repetida e a vazia são descartadas; a nova é criada com id 4.
	want := `"tags":[{"id":3,"title":"feira"},{"id":2,"title":"go"},{"id":4,"title":"novas ideias"}]`
	if !strings.Contains(w.Body.String(), want) {
		t.Fatalf("tags inesperadas: %s", w.Body)
	}
}

func TestTagsNaEdicao(t *testing.T) {
	db, h := newForm(t)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/edit/primeira-pauta", nil))
	mustContain(t, normalize(w.Body.String()),
		`<div class="input text"><label for="tag-string">Tags</label><input type="text" name="tag_string" id="tag-string" value="cakephp, go"></div>`)

	for _, tt := range []struct {
		tagString string
		want      []string
	}{
		{"go, Feira", []string{"feira", "go"}},
		{"", []string{}},
	} {
		w := postTo(h, "/articles/edit/primeira-pauta", url.Values{"tag_string": {tt.tagString}})
		if w.Code != http.StatusFound {
			t.Fatalf("edição com tag_string %q: %d %s", tt.tagString, w.Code, w.Body)
		}
		if got := tagTitles(getArticle(t, h, "primeira-pauta").Tags); !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("tag_string %q: tags %v, esperava %v", tt.tagString, got, tt.want)
		}
	}

	// Sem tag_string no corpo, as tags ficam como estão.
	postTo(h, "/articles/edit/primeira-pauta", url.Values{"tag_string": {"go"}})
	postTo(h, "/articles/edit/primeira-pauta", url.Values{"title": {"Primeira pauta nova"}})
	if got := tagTitles(getArticle(t, h, "primeira-pauta").Tags); !reflect.DeepEqual(got, []string{"go"}) {
		t.Fatalf("tags mudaram sem tag_string: %v", got)
	}

	// Excluir o artigo apaga as ligações (ON DELETE CASCADE).
	postTo(h, "/articles/delete/primeira-pauta", nil)
	var n int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM articles_tags WHERE article_id = 10").Scan(&n); err != nil || n != 0 {
		t.Fatalf("ligações restantes: %d %v", n, err)
	}
}

func TestTagged(t *testing.T) {
	_, h := newForm(t)
	for _, tt := range []struct {
		path string
		ids  []int64
		tags []string
	}{
		{"/articles/tagged/go", []int64{10}, []string{"go"}},
		{"/articles/tagged/feira/go", []int64{10, 20}, []string{"feira", "go"}},
		{"/articles/tagged/inexistente", []int64{}, []string{"inexistente"}},
		{"/articles/tagged", []int64{30}, []string{}},
		{"/articles/tagged/", []int64{30}, []string{}},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, jsonRequest(tt.path))
		var got struct {
			Articles []entity.Article `json:"articles"`
			Tags     []string         `json:"tags"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil {
			t.Fatalf("%s: %d %s", tt.path, w.Code, w.Body)
		}
		ids := []int64{}
		for _, a := range got.Articles {
			ids = append(ids, a.ID)
		}
		if !reflect.DeepEqual(ids, tt.ids) || !reflect.DeepEqual(got.Tags, tt.tags) {
			t.Fatalf("%s: artigos %v e tags %v", tt.path, ids, got.Tags)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/tagged/feira/go", nil))
	mustContain(t, normalize(w.Body.String()),
		`<h1>Artigos com as tags feira, go</h1>`, `<td>cakephp, go</td>`, `<td>feira</td>`)
}
