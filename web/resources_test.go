package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResourcesRegistraSoAcoesOferecidasESeusNomes(t *testing.T) {
	mux := http.NewServeMux()
	router := NewRouter(mux)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Article", r.PathValue("article_id"))
		w.Header().Set("ID", r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	})
	api := router.Scope("/api", "api:")
	articles := api.Resources("articles", "id", ResourceActions{Index: handler, View: handler})
	tags := articles.Member("article_id").Resources("tags", "id", ResourceActions{View: handler, Update: handler})
	for _, route := range []struct {
		name   string
		params map[string]string
		path   string
	}{
		{"api:articles:index", nil, "/api/articles"},
		{"api:articles:view", map[string]string{"id": "3"}, "/api/articles/3"},
		{"api:articles:tags:view", map[string]string{"article_id": "3", "id": "7"}, "/api/articles/3/tags/7"},
		{"api:articles:tags:update", map[string]string{"article_id": "3", "id": "7"}, "/api/articles/3/tags/7"},
	} {
		if target, err := router.URL(route.name, route.params, nil); err != nil || target != route.path {
			t.Fatalf("URL para %s = %q (%v)", route.name, target, err)
		}
	}
	if _, err := articles.URL("create", nil, nil); err == nil {
		t.Fatal("registrou a ação de criação omitida")
	}
	if _, err := tags.URL("view", map[string]string{"id": "7"}, nil); err == nil {
		t.Fatal("gerou URL aninhada sem o pai")
	}

	for _, test := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/articles", 204},
		{"GET", "/api/articles/3", 204},
		{"GET", "/api/articles/3/tags/7", 204},
		{"PUT", "/api/articles/3/tags/7", 204},
		{"PATCH", "/api/articles/3/tags/7", 204},
		{"POST", "/api/articles", 405},
		{"DELETE", "/api/articles/3", 405},
		{"GET", "/api/articles/3/tags", 404},
	} {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(test.method, test.path, nil))
		if res.Code != test.status {
			t.Fatalf("%s %s = %d, esperava %d", test.method, test.path, res.Code, test.status)
		}
		if test.status == 204 && test.path == "/api/articles/3/tags/7" {
			if res.Header().Get("Article") != "3" || res.Header().Get("ID") != "7" {
				t.Fatalf("parâmetros aninhados: %v", res.Header())
			}
		}
	}
}
