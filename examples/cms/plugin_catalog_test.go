package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestPluginCatalogoUsaConfiguracaoEOrdemDeBootstrap(t *testing.T) {
	settings, err := loadPluginCatalog(func(string) (string, bool) { return "", false })
	if err != nil || settings != (pluginCatalogConfig{Label: "Catálogo do CMS", Attempts: 2}) {
		t.Fatalf("camadas dos arquivos = %+v, %v", settings, err)
	}
	t.Setenv("VEREDA_CATALOG_LABEL", "Catálogo de homologação")
	t.Setenv("VEREDA_CATALOG_ATTEMPTS", "3")
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h, err := buildRoutes(db, orm.SQLite, false, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/plugin-catalog", nil))
		var got pluginCatalogResult
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
			t.Fatalf("plugin respondeu HTTP %d: %s (%v)", w.Code, w.Body, err)
		}
		want := pluginCatalogResult{"Catálogo de homologação", 2, []string{"bootstrap", "routes", "ready"},
			[]string{"Primeira pauta", "Mapa da feira", "Notas de campo"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("catálogo = %+v, esperado %+v", got, want)
		}
	}
	t.Setenv("VEREDA_CATALOG_ATTEMPTS", "1")
	if h, err := buildRoutes(db, orm.SQLite, false, slog.Default()); h != nil || err == nil || !strings.Contains(err.Error(), "aquecido") {
		t.Fatalf("sondagem esgotada = %v, %v", h, err)
	}
	t.Setenv("VEREDA_CATALOG_ATTEMPTS", "inválido")
	if h, err := buildRoutes(db, orm.SQLite, false, slog.Default()); h != nil || err == nil || !strings.Contains(err.Error(), "ambiente") {
		t.Fatalf("configuração inválida = %v, %v", h, err)
	}
}
