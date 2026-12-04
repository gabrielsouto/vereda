package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/console"
)

func TestSearchCatalogReindexaFixtureSQLite(t *testing.T) {
	t.Setenv("CMS_SQLSERVER_DSN", "")
	t.Setenv("CMS_MYSQL_DSN", "")
	t.Setenv("CMS_ELASTICSEARCH_ALIAS", "catalog")
	var titles []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/_doc/") {
			var article searchArticle
			if err := json.NewDecoder(r.Body).Decode(&article); err != nil {
				t.Errorf("documento: %v", err)
			}
			titles = append(titles, article.Title)
		}
		fmt.Fprint(w, `{"acknowledged":true}`)
	}))
	defer server.Close()
	t.Setenv("CMS_ELASTICSEARCH_URL", server.URL)
	program, err := newProgram()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	code := program.Execute(t.Context(), []string{"search", "catalog", "rebuild", "--index", "catalog-v1"}, console.Streams{Err: &stderr})
	server.Close()
	if code != 0 || !reflect.DeepEqual(titles, []string{"Primeira pauta", "Mapa da feira", "Notas de campo"}) {
		t.Fatalf("reindexação: código %d, títulos %v, %s", code, titles, stderr.String())
	}
}
