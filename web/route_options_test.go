package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestRouteURLVoltaAoDestinoEValidaVariantes(t *testing.T) {
	mux := http.NewServeMux()
	router := NewRouterAt(mux, "/portal")
	scope := router.Prefix("Editorial")
	destination := Destination{Prefix: "Editorial", Controller: "Editions", Action: "view"}
	handler := func(label string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Edition", label)
			w.Header().Set("ID", r.PathValue("id"))
			w.Header().Set("Query", r.URL.Query().Get("q"))
		})
	}
	patterns := map[string]string{"id": "[1-9][0-9]+"}
	scope.HandleRoute("json", "GET /editions/{id}", RouteOptions{
		Destination: destination, Host: "revista.example.org", Extension: "json", Patterns: patterns,
	}, handler("revista"))
	scope.HandleRoute("text", "GET /editions/{id}", RouteOptions{
		Destination: destination, Host: "revista.example.org", Extension: "txt", Patterns: patterns,
	}, handler("text"))
	scope.HandleRoute("archive", "GET /editions/{id}", RouteOptions{
		Destination: destination, Host: "arquivo.example.org", Extension: "json", Patterns: patterns,
	}, handler("arquivo"))
	scope.HandleRoute("literal", "GET /arquivo", RouteOptions{Extension: "txt"}, handler("literal"))
	scope.Handle("legacy", "GET /artigo/{id}", handler("legado"))
	scope.Handle("", "GET /sem-nome", handler("sem-nome"))

	options := RouteURL{
		Params: map[string]string{"id": "10"}, Query: url.Values{"q": {"café + pauta"}},
		Host: "revista.example.org:9443", Scheme: "https", Extension: "json",
	}
	want := "https://revista.example.org:9443/portal/editorial/editions/10.json?q=caf%C3%A9+%2B+pauta"
	target, err := router.URLForName("editorial:json", options)
	if target != want || err != nil {
		t.Fatalf("URL por nome = %q, %v; esperava %q", target, err, want)
	}
	target, err = router.URLForDestination(destination, options)
	if target != want || err != nil {
		t.Fatalf("URL por destino = %q, %v; esperava %q", target, err, want)
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	if response.Code != 200 || response.Header().Get("Edition") != "revista" ||
		response.Header().Get("ID") != "10" || response.Header().Get("Query") != "café + pauta" {
		t.Fatalf("URL gerada chegou a HTTP %d, %v", response.Code, response.Header())
	}
	relative, err := scope.URL("json", options.Params, options.Query)
	if relative != "/portal/editorial/editions/10.json?q=caf%C3%A9+%2B+pauta" || err != nil {
		t.Fatalf("URL relativa no escopo = %q, %v", relative, err)
	}
	legacy, err := scope.URL("legacy", options.Params, nil)
	if legacy != "/portal/editorial/artigo/10" || err != nil {
		t.Fatalf("URL de rota anterior = %q, %v", legacy, err)
	}
	for _, tc := range []struct{ url, label string }{
		{"https://revista.example.org/portal/editorial/editions/10.txt", "text"},
		{"https://arquivo.example.org/portal/editorial/editions/10.json", "arquivo"},
		{"/portal/editorial/arquivo.txt", "literal"},
		{legacy, "legado"},
		{"/portal/editorial/sem-nome", "sem-nome"},
		{"https://revista.example.org/portal/editorial/editions/010.json", ""},
		{"https://revista.example.org/portal/editorial/editions/10.exe", ""},
		{"https://revista.example.org/portal/editorial/editions/10", ""},
		{"https://arquivo.example.org/portal/editorial/editions/10.txt", ""},
		{"https://exemplo.org/portal/editorial/editions/10.json", ""},
		{"/portal/editorial/arquivo", ""},
	} {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, tc.url, nil))
		status := 200
		if tc.label == "" {
			status = 404
		}
		if res.Code != status || res.Header().Get("Edition") != tc.label {
			t.Fatalf("%s retornou HTTP %d, %v, queria %d %q", tc.url, res.Code, res.Header(), status, tc.label)
		}
	}
	for _, invalid := range []RouteURL{
		{Params: map[string]string{"id": "010"}},
		{Params: options.Params, Host: "arquivo.example.org"},
		{Params: options.Params, Extension: "xml"},
		{Params: options.Params, Scheme: "javascript"},
		{Params: options.Params, Host: "revista.example.org@outro.example.org"},
	} {
		if target, err := router.URLForName("editorial:json", invalid); target != "" || err == nil {
			t.Fatalf("opções inválidas geraram %q, %v", target, err)
		}
	}
	if target, err := router.URLForDestination(destination, RouteURL{Params: options.Params, Extension: "json"}); target != "" || err == nil {
		t.Fatalf("destino ambíguo gerou %q, %v", target, err)
	}
}

func TestRouteURLNaoEnviaUmSlugParaVarianteDeExtensao(t *testing.T) {
	router := NewRouter(http.NewServeMux())
	handler := http.NotFoundHandler()
	router.Handle("page", "GET /pages/{slug}", handler)
	router.HandleRoute("page:text", "GET /pages/{slug}", RouteOptions{Extension: "txt"}, handler)
	if path, err := router.URL("page", map[string]string{"slug": "arquivo.txt"}, nil); err == nil || path != "" {
		t.Fatalf("slug reservado gerou %q, %v", path, err)
	}
	if path, err := router.URL("page:text", map[string]string{"slug": "arquivo.txt"}, nil); err != nil || path != "/pages/arquivo.txt.txt" {
		t.Fatalf("variante TXT gerou %q, %v", path, err)
	}
}
