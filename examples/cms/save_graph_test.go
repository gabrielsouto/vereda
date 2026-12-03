package main

import (
	"context"
	"errors"
	"testing"

	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

func TestSaveGraphEntregaEventoDepoisDoCommit(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	articles := table.NewArticles(db, orm.SQLite)
	aborted := errors.New("evento após gravação recusou o vínculo")
	commits := 0
	plan := orm.SavePlan[int64]{
		Save: func(ctx context.Context, tx orm.Queryer, id *int64) error {
			articleTable := articles.Table
			articleTable.DB = tx
			var err error
			*id, err = articleTable.InsertID(ctx,
				orm.Column{Name: "title", Value: "Relato de teste"},
				orm.Column{Name: "slug", Value: "relato-de-teste"},
				orm.Column{Name: "user_id", Value: 7},
			)
			return err
		},
		Associations: []func(context.Context, orm.Queryer, *int64) error{
			func(ctx context.Context, tx orm.Queryer, id *int64) error {
				return articles.Tags.Link(ctx, tx, *id, []int64{1})
			},
		},
		AfterSave: func(context.Context, orm.Queryer, *int64) error { return aborted },
		AfterCommit: func(ctx context.Context, id int64) {
			commits++
			article, err := articles.FindBySlug(ctx, "relato-de-teste")
			if err != nil || article.ID != id || len(article.Tags) != 1 || article.Tags[0].ID != 1 {
				t.Fatalf("evento publicado antes do estado completo: %+v, %v", article, err)
			}
		},
	}
	if id, err := orm.SaveGraph(ctx, db, int64(0), plan); id != 0 || !errors.Is(err, aborted) || commits != 0 {
		t.Fatalf("gravação revertida publicou resultado: id=%d, err=%v, eventos=%d", id, err, commits)
	}
	if exists, err := articles.ExistsBy(ctx, "slug", "relato-de-teste"); err != nil || exists {
		t.Fatalf("gravação revertida deixou o artigo no banco: existe=%v, err=%v", exists, err)
	}
	plan.AfterSave = nil
	if id, err := orm.SaveGraph(ctx, db, int64(0), plan); id == 0 || err != nil || commits != 1 {
		t.Fatalf("commit não publicou a gravação: id=%d, err=%v, eventos=%d", id, err, commits)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := orm.SaveGraph(ctx, tx, int64(0), plan); !errors.Is(err, orm.ErrTransactionRequired) {
		t.Fatalf("transação externa aceitou evento de commit: %v", err)
	}
}
