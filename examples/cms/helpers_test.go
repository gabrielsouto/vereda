package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

// Senha de laboratório gravada pelas migrações 004 para os autores fictícios.
const labPassword = "vereda-lab"

// loginAs entra como o usuário e devolve o cookie de sessão.
func loginAs(t *testing.T, h http.Handler, email string) []*http.Cookie {
	t.Helper()
	form := url.Values{"email": {email}, "password": {labPassword}}
	w, csrf := csrfPost(h, "/users/login", "/users/login", form)
	if w.Code != http.StatusFound {
		t.Fatalf("login de %s: %d %s", email, w.Code, w.Body)
	}
	return append(w.Result().Cookies(), csrf...)
}

var hiddenToken = regexp.MustCompile(`name="(_csrfToken|_formToken)" value="([^"]+)"`)

// csrfPost carrega uma tela como navegador e envia seu token com os campos.
func csrfPost(h http.Handler, page, target string, form url.Values) (*httptest.ResponseRecorder, []*http.Cookie) {
	screen := httptest.NewRecorder()
	h.ServeHTTP(screen, httptest.NewRequest(http.MethodGet, page, nil))
	cookies := screen.Result().Cookies()
	values := make(url.Values, len(form)+1)
	for key, valuesForKey := range form {
		values[key] = valuesForKey
	}
	for _, match := range hiddenToken.FindAllStringSubmatch(screen.Body.String(), -1) {
		values.Set(match[1], match[2])
	}
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w, cookies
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

// bakedApp é usada pelos testes gerados pelo bake: as rotas do CMS sobre o
// SQLite da demonstração, com o cookie de lia@example.org.
func bakedApp(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	public := routes(db, orm.SQLite)
	return authed(public, loginCookies(t, public)), db
}
