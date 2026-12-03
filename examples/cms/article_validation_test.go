package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestValidacaoCompostaDeArtigos(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mux := routes(db, orm.SQLite)
	req := httptest.NewRequest(http.MethodPost, "/article-validation/create", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	anonymous := httptest.NewRecorder()
	mux.ServeHTTP(anonymous, req)
	if anonymous.Code != http.StatusFound || anonymous.Header().Get("Location") != "/users/login" {
		t.Fatalf("validação sem sessão: HTTP %d, %s", anonymous.Code, anonymous.Body)
	}

	handler := authed(mux, loginCookies(t, mux))
	for _, tc := range []struct {
		path string
		body string
		code int
		want string
	}{
		{"/create", `{}`, 422, `{"errors":{"title":{"_required":"Campo obrigatório"}}}`},
		{"/create", `{"title":9}`, 422, `{"errors":{"title":{"scalar":"Informe um texto"}}}`},
		{"/create", `{"title":"Título de exemplo"}`, 200, `{"valid":true,"scenario":"create"}`},
		{"/edit/primeira-pauta", `{}`, 200, `{"valid":true,"scenario":"edit"}`},
		{"/edit/primeira-pauta", `{"title":"Primeira pauta"}`, 200, `{"valid":true,"scenario":"edit"}`},
		{"/edit/primeira-pauta", `{"title":"Título revisado"}`, 422,
			`{"errors":{"revision_note":{"_required":"Informe o motivo da mudança de título"}}}`},
		{"/edit/primeira-pauta", `{"title":"Título revisado","revision_note":"Correção de estilo"}`, 200,
			`{"valid":true,"scenario":"edit"}`},
		{"/edit/mapa-da-feira", `{}`, 403, `{"error":"Acesso negado"}`},
		{"/edit/nao-existe", `{}`, 404, `{"error":"Recurso não encontrado"}`},
		{"/import", `{"source":"CMS-1","entries":[{"title":"Título de exemplo","source_id":"CMS-2"}]}`, 200,
			`{"valid":true,"scenario":"import"}`},
		{"/import", `{"source":"local","entries":[null,{},false,{"title":"Título de exemplo","source_id":"ruim"}]}`, 422,
			`{"errors":{"source":{"sourceCode":"Use letras maiúsculas, hífen e números"},
			"entries.0":{"_empty":"Informe um artigo"},"entries.1.title":{"_required":"Campo obrigatório"},
			"entries.1.source_id":{"_required":"Campo obrigatório"},"entries.2":{"object":"Informe um objeto"},
			"entries.3.source_id":{"sourceCode":"Use letras maiúsculas, hífen e números"}}}`},
	} {
		t.Run(tc.path+" "+tc.body, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/article-validation"+tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(w, req)
			var want, got any
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != tc.code || !reflect.DeepEqual(got, want) {
				t.Fatalf("HTTP %d %s (%v), esperava HTTP %d %s", w.Code, w.Body, err, tc.code, tc.want)
			}
		})
	}
	var title string
	if err := db.QueryRowContext(t.Context(), "SELECT title FROM articles WHERE id = 10").Scan(&title); err != nil || title != "Primeira pauta" {
		t.Fatalf("título depois da prévia = %q, %v", title, err)
	}
}
