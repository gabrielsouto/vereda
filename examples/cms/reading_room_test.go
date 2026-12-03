package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestSalaDeLeituraReutilizaCellEAplicaTemaLocal(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "UPDATE articles SET title = ? WHERE id = 10", "Pauta <em>&</em>"); err != nil {
		t.Fatal(err)
	}
	handler := routes(db, orm.SQLite)
	for _, tc := range []struct{ route, variant, heading, block string }{
		{"caderno", "caderno", "Notas &lt;em&gt;em revisão&lt;/em&gt;", "Artigo para revisão"},
		{"inicio", "base", "Leitura &amp; pesquisa", "Seleção da redação"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/reading-room/"+tc.route, nil))
		body := w.Body.String()
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: HTTP %d, %s", tc.route, w.Code, body)
		}
		for _, want := range []string{
			`<main id="reading-room"><h1>` + tc.heading + `</h1>`,
			"<h2>" + tc.block + "</h2>",
			`id="featured-article"`, `data-variant="` + tc.variant + `"`,
			`<p class="article-title">Pauta &lt;em&gt;&amp;&lt;/em&gt;</p>`,
		} {
			if strings.Count(body, want) != 1 {
				t.Errorf("%s: esperado uma ocorrência de %q em %s", tc.route, want, body)
			}
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/reading-room/ausente", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("página ausente: HTTP %d", w.Code)
	}
}
