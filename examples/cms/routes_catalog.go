package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/gabrielsouto/vereda/container"
	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/examples/cms/controller"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/web"
)

const (
	articlesKey       container.Key[*table.ArticlesTable]     = "Articles"
	publicArticlesKey container.Key[*table.ArticlesTable]     = "PublicArticles"
	liaArticlesKey    container.Key[*table.ArticlesTable]     = "LiaArticles"
	catalogLabelsKey  container.Key[controller.CatalogLabels] = "CatalogLabels"
)

type catalogLabels struct{ memo map[string]string }

func (l *catalogLabels) Label(title string) string {
	if label, ok := l.memo[title]; ok {
		return label
	}
	label := strings.TrimSpace(title)
	l.memo[title] = label
	return label
}

func catalogRegistry(articles *table.ArticlesTable) (*container.Registry, error) {
	r := &container.Registry{}
	if err := container.Instance(r, articlesKey, articles); err != nil {
		return nil, err
	}
	if err := container.Alias(r, publicArticlesKey, articlesKey); err != nil {
		return nil, err
	}
	if err := container.Register(r, liaArticlesKey, container.Shared, func(context.Context) (*table.ArticlesTable, error) {
		owned := table.NewArticles(articles.DB, articles.Dialect)
		owned.Events = &orm.TableEvents[entity.Article]{}
		owned.Events.Queries.On(orm.BeforeFind, 10, func(_ context.Context, e *event.Event[*orm.Query[entity.Article]]) error {
			*e.Data = e.Data.With(owned.OwnedBy("lia@example.org"))
			return nil
		})
		return &owned, nil
	}); err != nil {
		return nil, err
	}
	if err := container.Register(r, catalogLabelsKey, container.PerRequest, func(context.Context) (controller.CatalogLabels, error) {
		return &catalogLabels{memo: make(map[string]string)}, nil
	}); err != nil {
		return nil, err
	}
	return r, nil
}

func registerCatalogRoute(mux *http.ServeMux, dependencies *container.Container) {
	mux.HandleFunc("GET /article-catalog", web.JSON(func(r *http.Request) (controller.ArticleCatalog, error) {
		scope := dependencies.Scope(r.Context())
		articles, err := container.Resolve(scope, publicArticlesKey)
		if err != nil {
			return controller.ArticleCatalog{}, err
		}
		lia, err := container.Resolve(scope, liaArticlesKey)
		if err != nil {
			return controller.ArticleCatalog{}, err
		}
		labels, err := container.Resolve(scope, catalogLabelsKey)
		if err != nil {
			return controller.ArticleCatalog{}, err
		}
		return (controller.ArticleCatalogController{Articles: articles, LiaArticles: lia, Labels: labels}).Index(r.Context())
	}))
}
