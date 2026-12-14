package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMuxDoEscopo(t *testing.T) {
	serve := http.NewServeMux()
	router := NewRouter(serve)
	marked := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Escopo", "admin")
			next.ServeHTTP(w, r)
		})
	}
	var mux Mux = router.Prefix("Admin").With(marked).Mux()
	mux.HandleFunc("GET /tags", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("lista")) })
	mux.Handle("POST /tags/add", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusFound) }))
	w := httptest.NewRecorder()
	serve.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/tags", nil))
	if w.Body.String() != "lista" || w.Header().Get("X-Escopo") != "admin" {
		t.Fatalf("GET: %d %q %v", w.Code, w.Body, w.Header())
	}
	w = httptest.NewRecorder()
	serve.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/admin/tags/add", nil))
	if w.Code != http.StatusFound {
		t.Fatalf("POST: %d", w.Code)
	}
	var _ Mux = serve
}
