package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestRecursosDeArtigosETags(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	handler := routes(db, orm.SQLite)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, jsonRequest(path))
		return w
	}
	for _, tc := range []struct {
		path   string
		status int
		body   string
	}{
		{"/api/articles/10/tags/2", 200, `{"id":2,"title":"go"}`},
		{"/api/articles/20/tags/2", 404, `{"error":"Recurso não encontrado"}`},
		{"/api/articles/10/tags", 404, "404 page not found\n"},
	} {
		w := get(tc.path)
		if w.Code != tc.status || w.Body.String() != tc.body {
			t.Fatalf("%s: HTTP %d %s", tc.path, w.Code, w.Body)
		}
	}
	w := get("/api/articles?limit=1&page=2")
	if links := w.Header().Values("Link"); w.Code != 200 || !reflect.DeepEqual(links, []string{
		`</api/articles?limit=1&page=2>; rel="self"`, `</api/articles/20>; rel="item"`,
	}) {
		t.Fatalf("links REST da segunda página: HTTP %d %v", w.Code, links)
	}
	method := httptest.NewRecorder()
	handler.ServeHTTP(method, httptest.NewRequest(http.MethodOptions, "/api/articles/10", nil))
	if method.Code != 405 || method.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("método não registrado: HTTP %d %v", method.Code, method.Header())
	}
	if _, err := db.ExecContext(t.Context(), "DELETE FROM articles"); err != nil {
		t.Fatal(err)
	}
	empty := get("/api/articles")
	if links := empty.Header().Values("Link"); empty.Code != 200 || !reflect.DeepEqual(links, []string{`</api/articles>; rel="self"`}) {
		t.Fatalf("links na lista vazia: HTTP %d %v", empty.Code, links)
	}
}
