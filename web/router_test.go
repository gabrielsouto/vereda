package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestRouterGeraURLQueOMuxReconhece(t *testing.T) {
	mux := http.NewServeMux()
	router := NewRouter(mux)
	router.Handle("articles:view", "GET /conteudo/{slug}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Slug", r.PathValue("slug"))
		w.Header().Set("Busca", r.URL.Query().Get("q"))
	}))
	for _, tc := range []struct{ name, slug, want string }{
		{"espaço e barra", "a/b café?x", "/conteudo/a%2Fb%20caf%C3%A9%3Fx?q=x%2By"},
		{"segmento ponto", "..", "/conteudo/%2E%2E?q=x%2By"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, err := router.URL("articles:view", map[string]string{"slug": tc.slug}, url.Values{"q": {"x+y"}})
			if err != nil || target != tc.want {
				t.Fatalf("URL = %q, %v", target, err)
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
			if response.Code != 200 || response.Header().Get("Slug") != tc.slug || response.Header().Get("Busca") != "x+y" {
				t.Fatalf("a URL gerada não chegou à action: %d, %v", response.Code, response.Header())
			}
		})
	}

	router.Handle("home", "GET /{$}", http.NotFoundHandler())
	if target, err := router.URL("home", nil, nil); err != nil || target != "/" {
		t.Fatalf("URL da raiz = %q, %v", target, err)
	}
}

func TestRouterRejeitaParametrosIncorretos(t *testing.T) {
	router := NewRouter(http.NewServeMux())
	router.Handle("article", "GET /articles/{slug}", http.NotFoundHandler())
	for _, tc := range []struct {
		name   string
		params map[string]string
	}{
		{"ausente", nil},
		{"article", nil},
		{"article", map[string]string{"slug": ""}},
		{"article", map[string]string{"slug": "artigo", "id": "1"}},
	} {
		if target, err := router.URL(tc.name, tc.params, nil); target != "" || err == nil {
			t.Errorf("URL(%s, %v) = %q, %v", tc.name, tc.params, target, err)
		}
	}
}

func TestRouterRejeitaNomeDuplicado(t *testing.T) {
	router := NewRouter(http.NewServeMux())
	router.Handle("article", "GET /articles/{slug}", http.NotFoundHandler())
	defer func() {
		if recover() == nil {
			t.Fatal("esperava erro na configuração duplicada")
		}
	}()
	router.Handle("article", "GET /other/{slug}", http.NotFoundHandler())
}
