package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestLogin(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	h := routes(db, orm.SQLite)
	post := func(target string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	// Sem login, a tela de criação manda para o login com ?redirect=.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/add", nil))
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/users/login?redirect=%2Farticles%2Fadd" {
		t.Fatalf("add sem login: %d %v", w.Code, w.Header())
	}

	// O formulário de login mantém o ?redirect= no action.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/users/login?redirect=%2Farticles%2Fadd", nil))
	mustContain(t, normalize(w.Body.String()),
		`<form method="post" accept-charset="utf-8" action="/users/login?redirect=%2Farticles%2Fadd">`,
		`<input type="email" name="email" id="email" required="required" value="">`,
		`<input type="password" name="password" id="password" required="required">`,
		`<p class="session"><a href="/users/login">Entrar</a></p>`)

	// Senha errada: 200, Flash de erro, o e-mail volta e a senha não.
	w = post("/users/login", url.Values{"email": {"lia@example.org"}, "password": {"errada"}})
	body := normalize(w.Body.String())
	mustContain(t, body, `E-mail ou senha inválidos.`, `value="lia@example.org"`)
	if w.Code != 200 || strings.Contains(body, "errada") || len(w.Result().Cookies()) != 0 {
		t.Fatalf("login inválido: %d %v", w.Code, w.Result().Cookies())
	}
	if w := post("/users/login", url.Values{"email": {"ninguem@example.org"}, "password": {labPassword}}); w.Code != 200 {
		t.Fatalf("e-mail inexistente: %d", w.Code)
	}

	// Login certo volta para o redirect local; um redirect externo é trocado pela lista.
	for target, want := range map[string]string{
		"/users/login?redirect=%2Farticles%2Fadd":           "/articles/add",
		"/users/login?redirect=https%3A%2F%2Foutro.example": "/articles",
		"/users/login?redirect=%2F%2Foutro.example":         "/articles",
		"/users/login": "/articles",
	} {
		w := post(target, url.Values{"email": {"lia@example.org"}, "password": {labPassword}})
		if w.Code != http.StatusFound || w.Header().Get("Location") != want {
			t.Fatalf("login em %s: %d %v", target, w.Code, w.Header())
		}
	}

	// Logado, o layout mostra o usuário e a tela de criação abre.
	logged := authed(h, loginAs(t, h, "lia@example.org"))
	w = httptest.NewRecorder()
	logged.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/add", nil))
	mustContain(t, normalize(w.Body.String()), `<p class="session">Logado como lia@example.org · <a href="/users/logout">Sair</a></p>`)

	// Cookie alterado não vale: volta a ser anônimo.
	forged := loginAs(t, h, "lia@example.org")
	forged[0].Value += "x" // assinatura alterada
	w = httptest.NewRecorder()
	authed(h, forged).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/articles/add", nil))
	if w.Code != http.StatusFound {
		t.Fatalf("cookie alterado deveria ser recusado: %d", w.Code)
	}

	// Logout apaga a sessão e volta ao login.
	w = httptest.NewRecorder()
	logged.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/users/logout", nil))
	if c := w.Result().Cookies(); w.Code != http.StatusFound || w.Header().Get("Location") != "/users/login" || len(c) != 1 || c[0].MaxAge >= 0 {
		t.Fatalf("logout: %d %v %v", w.Code, w.Header(), c)
	}
}
