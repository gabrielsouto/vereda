package testsuite

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestBrowserIsolaCookiesEDevolveRedirecionamento(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "ficticia", Path: "/private"})
			http.Redirect(w, r, "/private", http.StatusFound)
			return
		}
		_, err := r.Cookie("session")
		if err != nil {
			http.Error(w, "Faça login", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	browser, guest := NewBrowser(t, handler), NewBrowser(t, handler)
	request := func(client *Browser, path string, status int) {
		t.Helper()
		got, err := client.Do(t.Context(), http.MethodGet, path, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		got.AssertStatus(t, status)
	}
	request(browser, "/login", http.StatusFound)
	if value, ok := browser.Cookie("/private", "session"); !ok || value != "ficticia" {
		t.Fatalf("cookie de sessão: %q, %t", value, ok)
	}
	if _, ok := browser.Cookie("/", "session"); ok {
		t.Fatal("cookie respeitava caminho restrito")
	}
	request(browser, "/private", http.StatusNoContent)
	request(guest, "/private", http.StatusUnauthorized)
	if _, err := browser.Do(t.Context(), http.MethodGet, "//example.org", nil, nil); err == nil {
		t.Fatal("aceitou um destino fora do servidor de teste")
	}
}

func TestBrowserPropagaPrazoDaRequisicao(t *testing.T) {
	client := NewBrowser(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	if _, err := client.Do(ctx, http.MethodGet, "/", nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("prazo HTTP: %v", err)
	}
}
