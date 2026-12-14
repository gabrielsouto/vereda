package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/command"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/schema"
)

// maintenance é o console de manutenção do binário do CMS, como
// "bin/cake routes", "bin/cake cache" e "bin/cake i18n extract": com
// argumentos, o binário executa um comando em vez de servir HTTP.
func maintenance() (*console.Program, error) {
	app := console.New("cms")
	err := command.RoutesContext(app, func(ctx context.Context) ([]*http.ServeMux, error) {
		// As rotas só são registradas; o banco de demonstração basta.
		db, err := data.Demo(ctx)
		if err != nil {
			return nil, err
		}
		_, muxes, err := buildApp(db, orm.SQLite, os.Getenv("VEREDA_HTTP_DIAGNOSTICS") == "1", slog.Default())
		return muxes, err
	})
	if err == nil {
		err = command.Cache(app, caches)
	}
	if err == nil {
		err = command.SchemaCache(app, func(ctx context.Context) (schema.Cached, func() error, error) {
			conn, err := data.Open(ctx)
			if err != nil {
				return schema.Cached{}, nil, err
			}
			return schema.Cached{Cache: schemaCache(), DB: conn.DB, Dialect: conn.Driver, Connection: "default"}, conn.DB.Close, nil
		})
	}
	if err == nil {
		err = command.I18n(app, "locales", func(name string) (string, error) {
			if name != "Caderno" {
				return "", fmt.Errorf("plugin %q não disponível", name)
			}
			return filepath.Join("readingroom", "caderno"), nil
		})
	}
	if err == nil {
		err = command.Version(app)
	}
	if err == nil {
		err = command.CounterCache(app, map[string]map[string]command.CounterRebuild{
			"Articles": {"Users": withCounterDB(func(db data.Connection) command.CounterRebuild {
				return table.NewArticles(db.Queries, db.Dialect).RebuildCounters
			})},
			"EditorialNotes": {"Users": withCounterDB(func(db data.Connection) command.CounterRebuild {
				return table.NewEditorialNotes(db.Queries, db.Dialect).RebuildCounters
			})},
		})
	}
	return app, err
}

func withCounterDB(model func(data.Connection) command.CounterRebuild) command.CounterRebuild {
	return func(ctx context.Context, limit, page int) error {
		conn, err := data.Open(ctx)
		if err != nil {
			return err
		}
		defer conn.DB.Close()
		return model(conn)(ctx, limit, page)
	}
}

// caches reúne as configurações do CMS, como Cache::configured() no Cake.
func caches() (*cache.Registry, error) {
	catalog, err := data.CatalogCache()
	if err != nil {
		return nil, err
	}
	registry := &cache.Registry{}
	for _, c := range []*cache.Cache{catalog, schemaCache()} {
		if err := registry.Add(c); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

// schemaCache guarda a introspecção das tabelas, como o _cake_model_. Com
// CMS_CACHE_DIR, fica em arquivos ao lado do cache do catálogo.
func schemaCache() *cache.Cache {
	var store cache.Store = &cache.Memory{}
	if dir := os.Getenv("CMS_CACHE_DIR"); dir != "" {
		store = cache.File{Dir: dir}
	}
	return &cache.Cache{Name: "_vereda_model_", Store: store, Prefix: "schema_"}
}
