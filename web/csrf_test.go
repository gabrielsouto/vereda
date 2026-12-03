package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCSRFProtegeFormulario(t *testing.T) {
	key := []byte("chave de teste CSRF")
	h := (CSRF{Key: key}).Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/editar", nil))
	cookie := res.Result().Cookies()[0]
	req := httptest.NewRequest(http.MethodGet, "/editar", nil)
	req.AddCookie(cookie)
	token, valid := (Session[string]{Name: "vereda_csrf", Key: key}).Read(req)
	if !valid || token == "" {
		t.Fatal("GET não iniciou a sessão do formulário")
	}

	for _, tc := range []struct {
		name, path, token string
		cookie            *http.Cookie
		want              int
	}{
		{"válido", "/editar", token, cookie, http.StatusNoContent},
		{"sem token", "/editar", "", cookie, http.StatusForbidden},
		{"só na URL", "/editar?_csrfToken=" + url.QueryEscape(token), "", cookie, http.StatusForbidden},
		{"token incorreto", "/editar", "incorreto", cookie, http.StatusForbidden},
		{"sem cookie", "/editar", token, nil, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"_csrfToken": {tc.token}}
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if tc.cookie != nil {
				req.AddCookie(tc.cookie)
			}
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != tc.want {
				t.Fatalf("HTTP %d, queria %d", res.Code, tc.want)
			}
		})
	}
}
