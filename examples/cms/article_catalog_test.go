package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"github.com/gabrielsouto/vereda/container"
	"github.com/gabrielsouto/vereda/examples/cms/controller"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

type recordingCatalogLabels struct{ next int }

func (l *recordingCatalogLabels) Label(title string) string {
	l.next++
	return strconv.Itoa(l.next) + " " + title
}

func TestCatalogoResolveAliasesEPermiteSubstituirServico(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	articles := table.NewArticles(db, orm.SQLite)
	registry, err := catalogRegistry(&articles)
	if err != nil {
		t.Fatal(err)
	}
	var factories int
	err = container.Replace(registry, catalogLabelsKey, container.PerRequest, func(context.Context) (controller.CatalogLabels, error) {
		factories++
		return &recordingCatalogLabels{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	app, err := registry.Build(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	scope := app.Scope(t.Context())
	public, err := container.Resolve(scope, publicArticlesKey)
	if err != nil || public != &articles {
		t.Fatalf("alias público = %v, %v", public, err)
	}
	lia, err := container.Resolve(scope, liaArticlesKey)
	if err != nil || lia == public || lia.Name != public.Name {
		t.Fatalf("Tables não apontam de forma independente para a mesma tabela: %v, %v", lia, err)
	}
	mux := http.NewServeMux()
	registerCatalogRoute(mux, app)
	for range 2 {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/article-catalog", nil))
		var got controller.ArticleCatalog
		if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || err != nil {
			t.Fatalf("catálogo: HTTP %d, %s, %v", w.Code, w.Body, err)
		}
		if !slices.Equal(got.Articles, []controller.CatalogArticle{{ID: 10, Title: "1 Primeira pauta"}, {ID: 20, Title: "2 Mapa da feira"}, {ID: 30, Title: "3 Notas de campo"}}) ||
			!slices.Equal(got.LiaArticles, []controller.CatalogArticle{{ID: 10, Title: "4 Primeira pauta"}, {ID: 30, Title: "5 Notas de campo"}}) {
			t.Fatalf("resultado do serviço substituto = %+v", got)
		}
	}
	if factories != 2 {
		t.Fatalf("a fábrica executou %d vezes em duas requisições", factories)
	}
	second, err := container.Resolve(app.Scope(t.Context()), liaArticlesKey)
	if err != nil || second != lia {
		t.Fatalf("a segunda requisição perdeu a Table compartilhada: %v", err)
	}
}
