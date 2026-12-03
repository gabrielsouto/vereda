package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestTraducoesDeArtigo(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	h := routes(db, orm.SQLite)
	author := authed(h, loginCookies(t, h))
	other := authed(h, loginAs(t, h, "rui@example.org"))
	save := func(handler http.Handler, translations string, status int) {
		t.Helper()
		body := `{"slug":"primeira-pauta","translations":` + translations + `}`
		req := httptest.NewRequest(http.MethodPost, "/article-translations", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("gravar %s: HTTP %d, esperava %d: %s", translations, w.Code, status, w.Body)
		}
	}
	read := func(query, want string) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, jsonRequest("/article-translations/primeira-pauta"+query))
		if w.Code != 200 || w.Body.String() != want {
			t.Fatalf("ler %s: HTTP %d %s, esperava %s", query, w.Code, w.Body, want)
		}
	}
	const base = `{"id":10,"title":"Primeira pauta","translations":{}}`
	read("?locale=fr", base)
	const initial = `{"en":{"title":"First assignment"},"es":{"title":"Primera tarea"}}`
	save(other, initial, http.StatusForbidden)
	read("?locale=en", base)
	save(author, initial, http.StatusOK)
	read("?locale=fr&include=es", `{"id":10,"title":"First assignment","translations":{"es":{"title":"Primera tarea"}}}`)
	read("?locale=pt", base)
	save(author, `{"es":{"title":"Tarea revisada"}}`, http.StatusOK)
	const edited = `{"id":10,"title":"Tarea revisada","translations":{"en":{"title":"First assignment"},"es":{"title":"Tarea revisada"}}}`
	read("?locale=es&include=en,es", edited)
	_, err = db.ExecContext(t.Context(), `CREATE TRIGGER reject_translation BEFORE UPDATE OF title ON articles_translations
		WHEN NEW.title = 'blocked translation' BEGIN SELECT RAISE(ABORT, 'translation rejected'); END`)
	if err != nil {
		t.Fatal(err)
	}
	save(author, `{"en":{"title":"Will be rolled back"},"es":{"title":"blocked translation"}}`, http.StatusInternalServerError)
	read("?locale=es&include=en,es", edited)
}
