package main

import (
	"testing"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

func TestCounterCacheDosArtigos(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	articles := table.NewArticles(db, orm.SQLite)

	conferir := func(autor, want int64) {
		t.Helper()
		var cache, real int64
		err := db.QueryRowContext(ctx, `SELECT article_count,
			(SELECT COUNT(*) FROM articles WHERE user_id = users.id) FROM users WHERE id = ?`, autor).Scan(&cache, &real)
		if err != nil || cache != want || real != want {
			t.Fatalf("autor %d: cache=%d, total real=%d, queria %d (%v)", autor, cache, real, want, err)
		}
	}

	conferir(7, 2)
	conferir(9, 1)
	tag := "go"
	article := entity.Article{Title: "Artigo com contador", UserID: 7, TagString: &tag}
	if err := articles.Save(ctx, &article); err != nil {
		t.Fatal(err)
	}
	conferir(7, 3)

	moved := article
	moved.UserID = 9
	if err := articles.SaveChanges(ctx, article, moved); err != nil {
		t.Fatal(err)
	}
	conferir(7, 2)
	conferir(9, 2)

	if _, err := db.ExecContext(ctx, `CREATE TRIGGER bloqueia_contador BEFORE UPDATE OF article_count ON users
		WHEN NEW.id = 9 BEGIN SELECT RAISE(ABORT, 'contador bloqueado para teste'); END`); err != nil {
		t.Fatal(err)
	}
	if err := articles.Delete(ctx, moved); err == nil {
		t.Fatal("exclusão deveria reverter quando o contador falha")
	}
	if got, err := articles.FindBySlug(ctx, article.Slug); err != nil || got.TagList() != tag {
		t.Fatalf("rollback da exclusão perdeu artigo ou junção: %+v (%v)", got, err)
	}
	conferir(9, 2)
	if _, err := db.ExecContext(ctx, "DROP TRIGGER bloqueia_contador"); err != nil {
		t.Fatal(err)
	}
	if err := articles.Delete(ctx, moved); err != nil {
		t.Fatal(err)
	}
	conferir(9, 1)
}
