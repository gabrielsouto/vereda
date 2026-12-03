package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

func TestEscoposAninhadosDoRouter(t *testing.T) {
	mux := http.NewServeMux()
	router := NewRouter(mux)
	var order []string
	middleware := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		order = append(order, "handler")
		w.Header().Set("Slugs", r.PathValue("slug"))
		w.Header().Set("Busca", r.URL.Query().Get("q"))
	})
	admin := router.Prefix("Admin").With(middleware("admin"))
	articles := admin.Scope("/articles", "articles:").With(middleware("articles"))
	articles.Handle("view", "GET /{slug}", handler)
	articles.Handle("index", "GET /", handler)
	articles.Handle("", "GET /files/{slug...}", handler)
	admin.Handle("home", "GET /", handler)
	router.Handle("articles:view", "GET /articles/{slug}", handler)
	params := map[string]string{"slug": "uma/pauta"}
	query := url.Values{"q": {"café"}}
	target, err := articles.URL("view", params, query)
	global, globalErr := router.URL("admin:articles:view", params, query)
	if err != nil || globalErr != nil || target != "/admin/articles/uma%2Fpauta?q=caf%C3%A9" || global != target {
		t.Fatalf("URLs inconsistentes: %q (%v), %q (%v)", target, err, global, globalErr)
	}

	for _, tc := range []struct {
		method, path string
		status       int
		sequence     []string
	}{
		{"GET", target, 200, []string{"admin", "articles", "handler"}},
		{"GET", "/admin/articles", 200, []string{"admin", "articles", "handler"}},
		{"GET", "/admin/articles/files/a/b", 200, []string{"admin", "articles", "handler"}},
		{"HEAD", "/admin", 200, []string{"admin", "handler"}},
		{"GET", "/articles/abc", 200, []string{"handler"}},
		{"GET", "/admin/extra", 404, nil},
		{"POST", "/admin/articles/abc", 405, nil},
	} {
		order = nil
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status || !reflect.DeepEqual(order, tc.sequence) {
			t.Fatalf("%s %s: status %d, ordem %v", tc.method, tc.path, w.Code, order)
		}
		if tc.path == target && (w.Header().Get("Slugs") != "uma/pauta" || w.Header().Get("Busca") != "café") {
			t.Fatalf("parâmetros perdidos na rota: %v", w.Header())
		}
	}
}

func TestEscopoRecusaCaminhosDinamicosOuExternos(t *testing.T) {
	for _, path := range []string{"/{id}", "//exemplo", "/a/../b", "https://example.org"} {
		t.Run(path, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("escopo inválido aceito: %q", path)
				}
			}()
			NewRouter(http.NewServeMux()).Scope(path, "")
		})
	}
}
