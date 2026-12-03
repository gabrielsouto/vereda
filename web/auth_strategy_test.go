package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthenticateParaNaPrimeiraEstrategiaAplicavel(t *testing.T) {
	var fallbacks int
	session := Strategy[string]{Name: "session", Resolve: func(*http.Request) (string, AuthState, error) {
		fallbacks++
		return "Lia", Authenticated, nil
	}}
	basic := Basic(func(_ context.Context, input BasicCredentials) (string, bool, error) {
		if input.Username == "falha" {
			return "", false, errors.New("provedor indisponível")
		}
		return "Rui", input == (BasicCredentials{"rui", "fixture"}), nil
	})
	identity := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _ := Identity[string](r.Context())
		w.Header().Set("X-Test-User", user)
		w.Header().Set("X-Test-Method", AuthenticationMethod(r.Context()))
	})
	handler := Authenticate(nil, basic, session)(RequireAPI[string]("Basic")(identity))
	for _, tc := range []struct {
		username, password string
		code               int
		user, method       string
	}{
		{"", "", 200, "Lia", "session"},
		{"rui", "fixture", 200, "Rui", "basic"},
		{"rui", "errada", 401, "", ""},
		{"falha", "fixture", 500, "", ""},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.username != "" {
			r.SetBasicAuth(tc.username, tc.password)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.code || w.Header().Get("X-Test-User") != tc.user || w.Header().Get("X-Test-Method") != tc.method {
			t.Fatalf("HTTP %d %v %s", w.Code, w.Header(), w.Body)
		}
	}
	if fallbacks != 1 {
		t.Fatalf("sessão foi consultada %d vezes", fallbacks)
	}
}

func TestAuthenticateRecusaIdentidadeHerdadaSeCredencialForRejeitada(t *testing.T) {
	reject := Strategy[int]{Name: "reject", Resolve: func(*http.Request) (int, AuthState, error) {
		return 0, Rejected, nil
	}}
	inner := Authenticate(nil, reject)(RequireAPI[int]("Basic")(http.NotFoundHandler()))
	outer := Authenticate(nil, Strategy[int]{Name: "outer", Resolve: func(*http.Request) (int, AuthState, error) {
		return 7, Authenticated, nil
	}})(inner)
	w := httptest.NewRecorder()
	outer.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != 401 {
		t.Fatalf("estado herdado aceito: HTTP %d", w.Code)
	}
}
