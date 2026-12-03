package main

import (
	"errors"
	"testing"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/validation"
)

func TestRegrasDosArtigos(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	articles := table.NewArticles(db, orm.SQLite)

	conferir := func(err error, field, rule string) {
		t.Helper()
		var fields validation.Errors
		if !errors.As(err, &fields) || fields[field][rule] == "" {
			t.Fatalf("esperava erro %s.%s, recebi %v", field, rule, err)
		}
	}

	_, err = articles.NewEntity(entity.ArticleInput{})
	conferir(err, "title", "_required")
	before, err := articles.FindBySlug(ctx, "primeira-pauta")
	if err != nil {
		t.Fatal(err)
	}
	after, err := articles.PatchEntity(before, entity.ArticleInput{})
	if err != nil || after.Title != before.Title {
		t.Fatalf("edição parcial alterou o título: %q, %v", after.Title, err)
	}
	after.UserID = 999
	conferir(articles.SaveChanges(ctx, before, after), "user_id", "_existsIn")
	reloaded, err := articles.FindBySlug(ctx, before.Slug)
	if err != nil || reloaded.UserID != before.UserID {
		t.Fatalf("edição com referência inválida foi aplicada: %v, %v", reloaded, err)
	}

	id := before.ID
	unique := func(except *int64) error {
		return validation.CheckAll(ctx, articles.Unique("slug", before.Slug, except, "_isUnique", "Slug já cadastrado"))
	}
	if err := unique(&id); err != nil {
		t.Fatalf("o próprio registro não pode colidir na edição: %v", err)
	}
	conferir(unique(nil), "slug", "_isUnique")
}
