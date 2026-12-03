package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gabrielsouto/vereda/app"
	"github.com/gabrielsouto/vereda/config"
	"github.com/gabrielsouto/vereda/container"
	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/web"
)

//go:embed configuration/catalog-*.json
var catalogConfig embed.FS

type pluginCatalogConfig struct {
	Label    string `json:"label"`
	Attempts int    `json:"attempts"`
}

func loadPluginCatalog(lookup func(string) (string, bool)) (pluginCatalogConfig, error) {
	return config.Load(
		config.JSON[pluginCatalogConfig](catalogConfig, "configuration/catalog-plugin.json"),
		config.JSON[pluginCatalogConfig](catalogConfig, "configuration/catalog-cms.json"),
		config.Layer[pluginCatalogConfig]{Name: "ambiente", Apply: func(c *pluginCatalogConfig) error {
			if label, ok := lookup("VEREDA_CATALOG_LABEL"); ok {
				c.Label = label
			}
			if value, ok := lookup("VEREDA_CATALOG_ATTEMPTS"); ok {
				attempts, err := strconv.Atoi(value)
				if err != nil || attempts < 1 || attempts > 10 {
					return fmt.Errorf("VEREDA_CATALOG_ATTEMPTS deve ser um inteiro entre 1 e 10")
				}
				c.Attempts = attempts
			}
			return nil
		}},
	)
}

const pluginCatalogKey container.Key[*catalogPluginService] = "CatalogPlugin"

type catalogPluginService struct {
	articles table.ArticlesTable
	config   pluginCatalogConfig
	attempts int
	phases   []string
}

type pluginCatalogResult struct {
	Label    string   `json:"label"`
	Attempts int      `json:"attempts"`
	Phases   []string `json:"phases"`
	Articles []string `json:"articles"`
}

func catalogPlugin(articles table.ArticlesTable, settings pluginCatalogConfig) app.Plugin {
	transient := errors.New("catálogo de demonstração ainda não aquecido")
	return app.Plugin{
		Name: "Catalog",
		Services: func(registry *container.Registry) error {
			return container.Register(registry, pluginCatalogKey, container.Shared, func(context.Context) (*catalogPluginService, error) {
				return &catalogPluginService{articles: articles, config: settings}, nil
			})
		},
		Events: func(bus *event.Bus[*app.Application]) error {
			bus.On(app.Bootstrap, 0, func(ctx context.Context, e *event.Event[*app.Application]) error {
				catalog, err := container.Resolve(e.Data.Services.Scope(ctx), pluginCatalogKey)
				if err != nil {
					return err
				}
				catalog.phases = append(catalog.phases, "bootstrap")
				policy := app.Retry{Attempts: catalog.config.Attempts, Retryable: func(err error) bool {
					return errors.Is(err, transient)
				}}
				// Uma sondagem fictícia falha uma vez em cada inicialização.
				warmed := false
				catalog.attempts, err = policy.Run(ctx, func(context.Context) error {
					if !warmed {
						warmed = true
						return transient
					}
					return nil
				})
				return err
			})
			bus.On(app.Ready, 0, func(ctx context.Context, e *event.Event[*app.Application]) error {
				catalog, err := container.Resolve(e.Data.Services.Scope(ctx), pluginCatalogKey)
				if err == nil {
					catalog.phases = append(catalog.phases, "ready")
				}
				return err
			})
			return nil
		},
		Routes: func(ctx context.Context, router *web.Router, runtime *app.Application) error {
			catalog, err := container.Resolve(runtime.Services.Scope(ctx), pluginCatalogKey)
			if err != nil {
				return err
			}
			router.Handle("catalog:plugin", "GET /plugin-catalog", web.JSON(catalog.index))
			catalog.phases = append(catalog.phases, "routes")
			return nil
		},
	}
}

func (c *catalogPluginService) index(r *http.Request) (pluginCatalogResult, error) {
	articles, err := c.articles.Find().OrderByID().All(r.Context())
	if err != nil {
		return pluginCatalogResult{}, err
	}
	titles := make([]string, 0, len(articles))
	for _, article := range articles {
		titles = append(titles, article.Title)
	}
	return pluginCatalogResult{c.config.Label, c.attempts, c.phases, titles}, nil
}
