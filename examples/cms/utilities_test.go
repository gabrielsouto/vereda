package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestUtilityCatalogUsaArtigoEDadosFicticios(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const title = "Pesquisa & <Café>"
	if _, err := db.ExecContext(t.Context(), "UPDATE articles SET title = ? WHERE id = 10", title); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	routes(db, orm.SQLite).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/utility-catalog", nil))
	var got utilityResult
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
		t.Fatalf("recebeu HTTP %d, %s, %v", w.Code, w.Body, err)
	}
	if got.Original != title || got.JSON.ID != 10 || got.JSON.Title != title || got.XML != got.JSON {
		t.Errorf("leitura ou conversão de artigo divergente: %+v", got)
	}
	if !reflect.DeepEqual(got.Updated, []any{"Ação & Café", "Revisão de café"}) || got.Unicode["slug"] != "Acao-Cafe" {
		t.Errorf("atualização ou Unicode divergente: %+v", got)
	}
	if got.Security.Bytes != 32 || !got.Security.Equal || got.Security.Changed {
		t.Errorf("geração ou comparação divergente: %+v", got.Security)
	}
}

func TestFixtureTemporariaLimpaOArquivoEDiretorio(t *testing.T) {
	root := t.TempDir()
	got, err := inspectUtilityCatalog(root, utilityArticle{ID: 10, Title: "Água"})
	if err != nil || got.File != "catalog.json" {
		t.Fatalf("fixture de catálogo: %+v, %v", got, err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("diretório de teste contém %v, %v", entries, err)
	}
}
