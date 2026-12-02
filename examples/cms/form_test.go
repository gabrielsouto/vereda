package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func newForm(t *testing.T) (*sql.DB, http.Handler) {
	t.Helper()
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	h := routes(db, orm.SQLite)
	return db, authed(h, loginAs(t, h, "lia@example.org"))
}

// postForm envia o formulário como um navegador na mesma origem.
func postForm(h http.Handler, values url.Values, site string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/articles/add", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", site)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func normalize(s string) string { return strings.Join(strings.Fields(s), " ") }

func mustContain(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(body, p) {
			t.Fatalf("faltou %q em:\n%s", p, body)
		}
	}
}

func TestAddFormVazio(t *testing.T) {
	_, h := newForm(t)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/add", nil))
	if w.Code != 200 {
		t.Fatalf("GET /articles/add: %d", w.Code)
	}
	mustContain(t, normalize(w.Body.String()),
		`<form method="post" accept-charset="utf-8" action="/articles/add">`,
		`<div class="input text required"><label for="title">Título</label><input type="text" name="title" id="title" required="required" maxlength="200" value=""></div>`,
	)
	if strings.Contains(w.Body.String(), `name="user_id"`) {
		t.Fatal("o autor não deveria aparecer no formulário: é o usuário logado")
	}
}

func TestAddFormSalvaERedireciona(t *testing.T) {
	db, h := newForm(t)
	w := postForm(h, url.Values{"title": {"Roteiro da Água"}, "user_id": {"9"}, "slug": {"ignorado"}}, "same-origin")
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/articles" {
		t.Fatalf("POST válido: %d %v", w.Code, w.Header())
	}
	// O user_id 9 do corpo é ignorado: o autor é a usuária logada (7).
	var slug string
	var user int64
	if err := db.QueryRowContext(t.Context(), "SELECT slug, user_id FROM articles WHERE id = 31").Scan(&slug, &user); err != nil || slug != "roteiro-da-agua" || user != 7 {
		t.Fatalf("artigo não gravado: %q %d %v", slug, user, err)
	}

	// A página seguinte mostra o Flash uma vez e apaga o cookie.
	cookies := w.Result().Cookies()
	req := httptest.NewRequest(http.MethodGet, "/articles", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	next := httptest.NewRecorder()
	h.ServeHTTP(next, req)
	mustContain(t, normalize(next.Body.String()),
		`<main><div class="message success" onclick="this.classList.add('hidden')">Artigo salvo.</div>`,
		`<a href="/articles/roteiro-da-agua">Roteiro da Água</a>`,
	)
	if c := next.Result().Cookies(); len(c) != 1 || c[0].Name != "flash" || c[0].MaxAge >= 0 {
		t.Fatalf("o cookie do Flash deveria ser apagado: %v", c)
	}
}

func TestAddFormErros(t *testing.T) {
	tests := []struct {
		name   string
		values url.Values
		want   []string
	}{
		{"título vazio", url.Values{"title": {""}}, []string{
			`<div class="input text required error"><label for="title">Título</label><input type="text" name="title" id="title" required="required" maxlength="200" value="" class="form-error"><div class="error-message" id="title-error">Informe o título</div></div>`,
		}},
		{"campos ausentes", url.Values{}, []string{
			`<div class="error-message" id="title-error">Campo obrigatório</div>`,
		}},
		{"título curto mantém os valores", url.Values{"title": {`Nota "x"`}, "tag_string": {"go"}}, []string{
			`value="Nota &#34;x&#34;" class="form-error"><div class="error-message" id="title-error">O título precisa de pelo menos 10 caracteres</div>`,
			`name="tag_string" id="tag-string" value="go"`,
		}},
		{"slug repetido", url.Values{"title": {"Mapa da Feira!"}}, []string{
			`value="Mapa da Feira!">`,
			`<div class="error-message" id="slug-error">Já existe um artigo com este slug</div>`,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, h := newForm(t)
			w := postForm(h, tt.values, "same-origin")
			if w.Code != http.StatusOK {
				t.Fatalf("POST com erros: %d", w.Code)
			}
			body := normalize(w.Body.String())
			mustContain(t, body, append([]string{
				`<main><div class="message error" onclick="this.classList.add('hidden');">Não foi possível salvar o artigo.</div>`,
			}, tt.want...)...)
			var n int
			if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM articles").Scan(&n); err != nil || n != 3 {
				t.Fatalf("nada deveria ser gravado: %d %v", n, err)
			}
		})
	}
}

func TestAddFormRecusaOutroSite(t *testing.T) {
	db, h := newForm(t)
	values := url.Values{"title": {"Roteiro da Água"}, "user_id": {"9"}}
	for _, path := range []string{"/articles/add", "/articles"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("POST de outro site em %s: %d", path, w.Code)
		}
	}
	var n int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM articles").Scan(&n); err != nil || n != 3 {
		t.Fatalf("nada deveria ser gravado: %d %v", n, err)
	}
}

func postTo(h http.Handler, path string, values url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestEditForm(t *testing.T) {
	db, h := newForm(t) // logada como lia, autora de "Primeira pauta"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/edit/primeira-pauta", nil))
	mustContain(t, normalize(w.Body.String()),
		`<form method="post" accept-charset="utf-8" action="/articles/edit/primeira-pauta">`,
		`value="Primeira pauta">`,
	)

	// Erro de validação: volta o valor digitado, sem gravar.
	w = postTo(h, "/articles/edit/primeira-pauta", url.Values{"title": {"Curto"}})
	mustContain(t, normalize(w.Body.String()),
		`Não foi possível atualizar o artigo.`, `value="Curto" class="form-error">`,
		`<div class="error-message" id="title-error">O título precisa de pelo menos 10 caracteres</div>`)

	// Edição válida: grava o título; o slug não muda, como no tutorial, e um
	// user_id no corpo não troca o autor.
	w = postTo(h, "/articles/edit/primeira-pauta", url.Values{"title": {"Primeira pauta revista"}, "user_id": {"9"}})
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/articles" {
		t.Fatalf("edição válida: %d %v", w.Code, w.Header())
	}
	var title, slug string
	var user int64
	if err := db.QueryRowContext(t.Context(), "SELECT title, slug, user_id FROM articles WHERE id = 10").Scan(&title, &slug, &user); err != nil ||
		title != "Primeira pauta revista" || slug != "primeira-pauta" || user != 7 {
		t.Fatalf("edição não gravada: %q %q %d %v", title, slug, user, err)
	}

	// Artigo de outro autor: 403 na tela, no envio e na exclusão.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/edit/mapa-da-feira", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("tela de edição de outro autor: %d", w.Code)
	}
	for _, path := range []string{"/articles/edit/mapa-da-feira", "/articles/delete/mapa-da-feira"} {
		if w := postTo(h, path, url.Values{"title": {"Tentativa de outro autor"}}); w.Code != http.StatusForbidden {
			t.Fatalf("POST %s de outro autor: %d", path, w.Code)
		}
	}
	if err := db.QueryRowContext(t.Context(), "SELECT title FROM articles WHERE id = 20").Scan(&title); err != nil || title != "Mapa da feira" {
		t.Fatalf("o artigo de outro autor mudou: %q %v", title, err)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/edit/sem-artigo", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("edição de artigo inexistente: %d", w.Code)
	}
}

func TestDelete(t *testing.T) {
	db, h := newForm(t)
	w := postTo(h, "/articles/delete/notas-de-campo", nil)
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/articles" {
		t.Fatalf("exclusão: %d %v", w.Code, w.Header())
	}
	req := httptest.NewRequest(http.MethodGet, "/articles", nil)
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	next := httptest.NewRecorder()
	h.ServeHTTP(next, req)
	body := normalize(next.Body.String())
	mustContain(t, body, `O artigo Notas de campo foi excluído.`)
	if strings.Contains(body, "notas-de-campo") {
		t.Fatalf("o artigo continua na lista:\n%s", body)
	}

	for _, tt := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPost, "/articles/delete/notas-de-campo", http.StatusNotFound},
		{http.MethodGet, "/articles/delete/primeira-pauta", http.StatusMethodNotAllowed},
	} {
		req := httptest.NewRequest(tt.method, tt.path, nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tt.status {
			t.Fatalf("%s %s: %d, esperava %d", tt.method, tt.path, w.Code, tt.status)
		}
	}
	var n int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM articles").Scan(&n); err != nil || n != 2 {
		t.Fatalf("esperava 2 artigos: %d %v", n, err)
	}
}
