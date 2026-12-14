package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGeracaoComArgumentoFixo(t *testing.T) {
	mux := http.NewServeMux()
	r := NewRouter(mux)
	dst := Destination{Controller: "Pages", Action: "display"}
	pass := []string{"home"}
	r.HandleRoute("home", "GET /{$}", RouteOptions{Destination: dst, Pass: pass}, http.NotFoundHandler())
	pass[0] = "mudou"
	r.HandleRoute("pages", "GET /pages/{page}", RouteOptions{Destination: dst}, http.NotFoundHandler())
	for _, tc := range []struct{ name, arg, want string }{{"", "home", "/"}, {"", "sobre", "/pages/sobre"}, {"home", "", "/"}} {
		var args []string
		if tc.arg != "" {
			args = []string{tc.arg}
		}
		if url, err := GenerateRoute(mux, tc.name, dst, RouteURL{}, args); err != nil || url != tc.want {
			t.Errorf("%+v: URL %q, erro %v", tc, url, err)
		}
	}
	if _, err := GenerateRoute(mux, "", dst, RouteURL{}, nil); !errors.Is(err, ErrNoRoute) {
		t.Fatalf("faltou o argumento fixo: %v", err)
	}
}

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

func TestTabelaDeRotasListaEConfereEnderecos(t *testing.T) {
	mux := http.NewServeMux()
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	public := NewRouter(mux)
	public.Handle("home", "GET /{$}", ok)
	public.HandleRoute("articles:view", "GET /articles/{slug}", RouteOptions{
		Destination: Destination{Controller: "Articles", Action: "view"}, Patterns: map[string]string{"slug": "[a-z-]+"},
	}, ok)
	public.HandleRoute("articles:view:json", "GET /articles/{slug}", RouteOptions{Extension: "json"}, ok)
	admin := public.Prefix("Admin").Scope("/articles", "articles:")
	admin.Handle("index", "GET /", ok)
	admin.Handle("view", "GET /{id}", ok)
	mux.Handle("GET /assets/", ok) // sem nome, fora da tabela
	portal := NewRouterAt(mux, "/portal")
	portal.Handle("portal:feed", "GET /feed", ok)

	var got []string
	for _, route := range Routes(mux) {
		got = append(got, route.Name+" "+route.Method+" "+route.Path)
	}
	want := []string{
		"home GET /", "articles:view GET /articles/{slug}", "articles:view:json GET /articles/{slug}.json",
		"admin:articles:index GET /admin/articles", "admin:articles:view GET /admin/articles/{id}", "portal:feed GET /portal/feed",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rotas:\n%s", strings.Join(got, "\n"))
	}
	if Routes(http.NewServeMux()) != nil {
		t.Fatal("outro ServeMux não deveria ter rotas")
	}
	for target, expect := range map[string]string{
		"/":                    "home map[]",
		"/articles/pauta":      "articles:view map[slug:pauta]",
		"/articles/pauta.json": "articles:view:json map[slug:pauta]",
		"/admin/articles":      "admin:articles:index map[]",
		"/admin/articles/7":    "admin:articles:view map[id:7]",
		"/portal/feed":         "portal:feed map[]",
	} {
		route, params, err := MatchRoute(mux, http.MethodGet, target)
		if err != nil || fmt.Sprint(route.Name, " ", params) != expect {
			t.Errorf("%s: %s %v (%v), esperava %s", target, route.Name, params, err, expect)
		}
	}
	for _, target := range []string{"/articles/Pauta", "/assets/app.css", "/nada", "/admin/articles/"} {
		if route, _, err := MatchRoute(mux, http.MethodGet, target); !errors.Is(err, ErrNoRoute) {
			t.Errorf("%s deveria ficar sem rota, recebi %q (%v)", target, route.Name, err)
		}
	}
	if _, _, err := MatchRoute(mux, http.MethodPost, "/articles/pauta"); !errors.Is(err, ErrNoRoute) {
		t.Errorf("POST não deveria casar: %v", err)
	}
}
