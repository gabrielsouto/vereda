package main

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/command"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

func TestRecomputaContadoresPorPagina(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "UPDATE users SET article_count = 42"); err != nil {
		t.Fatal(err)
	}
	app := console.New("cms")
	if err := command.CounterCache(app, map[string]map[string]command.CounterRebuild{
		"Articles": {"Users": table.NewArticles(db, orm.SQLite).RebuildCounters},
	}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		arguments []string
		code      int
		want      []int
	}{
		{[]string{"Articles", "--assoc", "Tags"}, console.ExitError, []int{42, 42}},
		{[]string{"Articles", "--page", "0"}, console.ExitError, []int{42, 42}},
		{[]string{"Articles", "--assoc", "Users", "--limit", "1", "--page", "2"}, console.ExitOK, []int{42, 1}},
		{[]string{"Articles", "--limit", "1"}, console.ExitOK, []int{2, 1}},
		{[]string{"Articles"}, console.ExitOK, []int{2, 1}},
	} {
		var errs bytes.Buffer
		code := app.Execute(ctx, append([]string{"counter_cache"}, test.arguments...), console.Streams{Err: &errs})
		if code != test.code {
			t.Fatalf("%v: saída %d, esperava %d: %s", test.arguments, code, test.code, &errs)
		}
		rows, err := db.QueryContext(ctx, "SELECT article_count FROM users ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for rows.Next() {
			var count int
			if err := rows.Scan(&count); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			got = append(got, count)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("%v: contagens %v, esperava %v", test.arguments, got, test.want)
		}
	}
}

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
