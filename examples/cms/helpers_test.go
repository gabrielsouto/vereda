package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Senha de laboratório gravada pelas migrações 004 para os autores fictícios.
const labPassword = "vereda-lab"

// loginAs entra como o usuário e devolve o cookie de sessão.
func loginAs(t *testing.T, h http.Handler, email string) []*http.Cookie {
	t.Helper()
	form := url.Values{"email": {email}, "password": {labPassword}}
	req := httptest.NewRequest(http.MethodPost, "/users/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("login de %s: %d %s", email, w.Code, w.Body)
	}
	return w.Result().Cookies()
}

// authed envia o cookie de sessão em toda requisição, como um navegador logado.
func authed(h http.Handler, cookies []*http.Cookie) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, c := range cookies {
			r.AddCookie(c)
		}
		h.ServeHTTP(w, r)
	})
}

// loginCookies é usada pelos testes gerados pelo bake: entra como lia@example.org.
func loginCookies(t *testing.T, h http.Handler) []*http.Cookie {
	return loginAs(t, h, "lia@example.org")
}
