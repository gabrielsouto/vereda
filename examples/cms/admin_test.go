package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/examples/cms/controller/admin"
	"github.com/gabrielsouto/vereda/orm"
)

func TestEscopoAdminDeArtigos(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	handler := routes(db, orm.SQLite)
	get := func(h http.Handler, path string, json bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if json {
			req.Header.Set("Accept", "application/json")
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	if res := get(handler, "/admin/articles", false); res.Code != 302 || res.Header().Get("Location") != "/users/login?redirect=%2Fadmin%2Farticles" {
		t.Fatalf("escopo público por engano: %d %v", res.Code, res.Header())
	}
	if res := get(handler, "/articles", true); res.Code != 200 {
		t.Fatalf("rota pública ficou atrás do middleware: %d", res.Code)
	}
	logged := authed(handler, loginAs(t, handler, "lia@example.org"))
	if res := get(logged, "/articles", false); !strings.Contains(res.Body.String(), `href="/admin/articles">Meus artigos</a>`) {
		t.Fatalf("faltou um link do índice público para o painel: %s", res.Body)
	}
	if res := get(logged, "/admin", false); res.Code != 302 || res.Header().Get("Location") != "/admin/articles" {
		t.Fatalf("destino do prefixo incorreto: %d %v", res.Code, res.Header())
	}
	res := get(logged, "/admin/articles", true)
	var articles admin.ArticleList
	if err := json.Unmarshal(res.Body.Bytes(), &articles); err != nil || res.Code != 200 || len(articles.Articles) != 2 ||
		articles.Articles[0].ID != 10 || articles.Articles[1].ID != 30 {
		t.Fatalf("lista administrativa incorreta: %d %s (%v)", res.Code, res.Body, err)
	}
	res = get(logged, "/admin/articles", false)
	if res.Code != 200 || !strings.Contains(res.Body.String(), `href="/admin/articles/primeira-pauta"`) ||
		strings.Contains(res.Body.String(), "Mapa da feira") {
		t.Fatalf("links administrativos incorretos: %d %s", res.Code, res.Body)
	}
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/admin/articles/primeira-pauta", 200},
		{"/admin/articles/mapa-da-feira", 403},
		{"/admin/articles/inexistente", 404},
		{"/articles/mapa-da-feira", 200},
	} {
		if res := get(logged, tc.path, true); res.Code != tc.status {
			t.Fatalf("%s: HTTP %d, esperava %d", tc.path, res.Code, tc.status)
		}
	}
}
