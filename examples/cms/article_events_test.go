package main

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

func TestEventosDaTableComVinculosECommit(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	articles := table.NewArticles(db, orm.SQLite)
	articles.Events = &orm.TableEvents[entity.Article]{}
	var trace []string
	for _, name := range []string{orm.BeforeRules, orm.AfterRules, orm.BeforeSave, orm.AfterSave} {
		articles.Events.Writes.On(name, 10, func(_ context.Context, e *event.Event[orm.WriteEvent[entity.Article]]) error {
			if e.Data.Tx == nil {
				t.Fatalf("%s: faltou a transação", e.Name)
			}
			trace = append(trace, e.Name)
			return nil
		})
	}
	articles.Events.Writes.On(orm.AfterCommit, 10, func(ctx context.Context, e *event.Event[orm.WriteEvent[entity.Article]]) error {
		if e.Data.Tx != nil || e.Data.Record.ID <= 0 {
			t.Fatalf("evento pós-commit com transação ou ID inválido: %+v", e.Data)
		}
		var links int
		err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM articles_tags WHERE article_id = ?", e.Data.Record.ID).Scan(&links)
		if err != nil || links != 1 {
			t.Fatalf("evento pós-commit viu %d vínculos: %v", links, err)
		}
		trace = append(trace, e.Name)
		return nil
	})
	tag := "go"
	a := entity.Article{Title: "Testar confirmação de eventos", UserID: 7, TagString: &tag}
	if err := articles.Save(ctx, &a); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(trace, []string{orm.BeforeRules, orm.AfterRules, orm.BeforeSave, orm.AfterSave, orm.AfterCommit}) {
		t.Fatalf("eventos confirmados = %v", trace)
	}
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER falha_links_eventos BEFORE INSERT ON articles_tags
		BEGIN SELECT RAISE(ABORT, 'falha de vínculo'); END`); err != nil {
		t.Fatal(err)
	}
	trace = nil
	failed := entity.Article{Title: "Testar reversão de eventos", UserID: 7, TagString: &tag}
	if err := articles.Save(ctx, &failed); err == nil || !slices.Equal(trace, []string{orm.BeforeRules, orm.AfterRules, orm.BeforeSave}) {
		t.Fatalf("gravação revertida: eventos %v, erro %v", trace, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM articles WHERE title = ?", failed.Title).Scan(&count); err != nil || count != 0 {
		t.Fatalf("gravação revertida deixou %d artigos: %v", count, err)
	}
}

func TestEventoAntesDaConsultaDaTable(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	articles := table.NewArticles(db, orm.SQLite)
	articles.Events = &orm.TableEvents[entity.Article]{}
	query := articles.Find().OrderByID()
	remove := articles.Events.Queries.On(orm.BeforeFind, 10, func(_ context.Context, e *event.Event[*orm.Query[entity.Article]]) error {
		*e.Data = e.Data.Where(orm.Condition{SQL: "{this}.user_id = ?", Args: []any{int64(7)}})
		return nil
	})
	page, err := query.Paginate(ctx, orm.PageRequest{Page: 1, Limit: 1})
	if err != nil || page.Paging.TotalCount != 2 || len(page.Items) != 1 || page.Items[0].UserID != 7 {
		t.Fatalf("listener não filtrou dados e total: %+v, %v", page, err)
	}
	remove()
	all, err := query.All(ctx)
	if err != nil || len(all) != 3 {
		t.Fatalf("consulta após remover listener: %+v, %v", all, err)
	}
	articles.Events.Queries.On(orm.BeforeFind, 1, func(_ context.Context, e *event.Event[*orm.Query[entity.Article]]) error {
		e.Stop()
		return nil
	})
	if _, err := query.OneBy(ctx, "id", 10); !errors.Is(err, orm.ErrEventStopped) {
		t.Fatalf("consulta interrompida = %v", err)
	}
}

func TestErroDeListenerDepoisDoCommitPreservaResultado(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	articles := table.NewArticles(db, orm.SQLite)
	articles.Events = &orm.TableEvents[entity.Article]{}
	articles.Events.Writes.On(orm.AfterCommit, 10, func(context.Context, *event.Event[orm.WriteEvent[entity.Article]]) error {
		return io.ErrUnexpectedEOF
	})
	draft := entity.Article{Title: "Artigo confirmado mas listener falhou", UserID: 7}
	err = articles.Save(ctx, &draft)
	var committed *orm.PostCommitError
	if !errors.As(err, &committed) || !errors.Is(err, io.ErrUnexpectedEOF) || draft.ID == 0 {
		t.Fatalf("erro pós-commit perdeu o resultado: %+v, %v", draft, err)
	}
	if stored, err := articles.FindBySlug(ctx, draft.Slug); err != nil || stored.ID != draft.ID {
		t.Fatalf("gravação confirmada não encontrada: %+v, %v", stored, err)
	}
}
