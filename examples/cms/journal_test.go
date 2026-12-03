package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestJornalReutilizaComponenteERevalidaPaginas(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mux := routes(db, orm.SQLite)
	get := func(path, header, value string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if header != "" {
			r.Header.Set(header, value)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct{ path, action, title string }{
		{"/journal/sobre", "display", "Sobre o jornal"},
		{"/journal-preview/criterios", "preview", "Critérios editoriais"},
	} {
		prefix := "beforeFilter,startup,action:" + tc.action + ",beforeRender,"
		w := get(tc.path, "", "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), "<h1>"+tc.title+"</h1>") ||
			w.Header().Get("X-Controller-Trace") != prefix+"render,afterFilter" ||
			w.Header().Get("Cache-Control") != "public, no-cache" || len(w.Result().Cookies()) != 0 {
			t.Fatalf("%s: HTTP %d, %v, %s", tc.path, w.Code, w.Header(), w.Body)
		}
		for header, value := range map[string]string{
			"If-None-Match": w.Header().Get("ETag"), "If-Modified-Since": w.Header().Get("Last-Modified"),
		} {
			cached := get(tc.path, header, value)
			if value == "" || cached.Code != 304 || cached.Body.Len() != 0 ||
				cached.Header().Get("X-Controller-Trace") != prefix+"afterFilter" {
				t.Fatalf("%s com %s: HTTP %d, %v, %s", tc.path, header, cached.Code, cached.Header(), cached.Body)
			}
		}
		blocked := get(tc.path+"?closed=1", "", "")
		if blocked.Code != 403 || blocked.Header().Get("X-Controller-Trace") != "beforeFilter" {
			t.Fatalf("%s bloqueada: HTTP %d, %v", tc.path, blocked.Code, blocked.Header())
		}
	}
	if w := get("/journal/inexistente", "If-None-Match", "*"); w.Code != 404 {
		t.Fatalf("página desconhecida: HTTP %d, %v", w.Code, w.Header())
	}
}
