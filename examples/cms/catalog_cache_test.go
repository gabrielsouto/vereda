package main

import (
	"context"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

func TestCacheDoCatalogoSegueOCommit(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	catalog := &cache.Cache{Name: "catalog", Store: &cache.Memory{Now: func() time.Time { return now }},
		Prefix: "cms_", Duration: time.Minute, Groups: []string{data.ArticlesGroup}}
	articles := table.NewArticles(db, orm.SQLite)
	articles.Cache = catalog

	list := func(author string) (int, bool) {
		t.Helper()
		ctx, trace := cache.WithTrace(ctx)
		query := articles.Find().OrderByID().Cache(catalog, "catalog_"+author)
		if author != "all" {
			query = query.With(articles.OwnedBy(author + "@example.org"))
		}
		rows, err := query.All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows), trace.Lookups()[0].Hit
	}
	expect := func(step, author string, count int, hit bool) {
		t.Helper()
		if n, h := list(author); n != count || h != hit {
			t.Fatalf("%s (%s): %d artigos, hit=%v; esperava %d, hit=%v", step, author, n, h, count, hit)
		}
	}
	expect("primeira leitura", "all", 3, false)
	expect("segunda leitura", "all", 3, true)
	expect("primeira leitura", "lia", 2, false)

	article := entity.Article{Title: "Pauta do cache", UserID: 7}
	if err := articles.Save(ctx, &article); err != nil {
		t.Fatal(err)
	}
	expect("após o commit", "all", 4, false)
	expect("após o commit", "lia", 3, false)

	duplicate := entity.Article{Title: "Pauta do cache", UserID: 7}
	if err := articles.Save(ctx, &duplicate); err == nil {
		t.Fatal("título repetido deveria desfazer a transação")
	}
	expect("após o rollback", "all", 4, true)

	edited := article
	edited.Title = "Pauta do cache revista"
	if err := articles.SaveChanges(ctx, article, edited); err != nil {
		t.Fatal(err)
	}
	expect("após a edição", "all", 4, false)
	if err := articles.Delete(ctx, edited); err != nil {
		t.Fatal(err)
	}
	expect("após a exclusão", "all", 3, false)
	expect("antes de expirar", "all", 3, true)
	now = now.Add(time.Minute)
	expect("após expirar", "all", 3, false)
}

func TestConfiguracaoDoCacheDoCatalogo(t *testing.T) {
	t.Setenv("CMS_CACHE_DIR", t.TempDir())
	t.Setenv("CMS_CACHE_DURATION", "2s")
	c, err := data.CatalogCache()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Store.(cache.File); !ok || c.Duration != 2*time.Second {
		t.Fatalf("configuração inesperada %+v", c)
	}
	if err := c.Write(context.Background(), "x", 1); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CMS_CACHE_DURATION", "-1s")
	if _, err := data.CatalogCache(); err == nil {
		t.Fatal("duração negativa deveria falhar")
	}
}
