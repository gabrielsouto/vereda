package main

import (
	"database/sql"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

func TestTimestampDosArtigos(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tabela := table.NewArticles(db, orm.SQLite)
	agora := time.Date(2026, time.January, 2, 10, 0, 0, 0, time.UTC)
	tabela.Timestamp.Now = func() time.Time { return agora }

	conferir := func(id int64, created, modified time.Time) {
		t.Helper()
		var inicio, fim sql.NullTime
		err := db.QueryRowContext(ctx, "SELECT created, modified FROM articles WHERE id = ?", id).Scan(&inicio, &fim)
		if err != nil || inicio.Valid != !created.IsZero() || fim.Valid != !modified.IsZero() ||
			!inicio.Time.Equal(created) || !fim.Time.Equal(modified) {
			t.Fatalf("datas do artigo %d: %v e %v, erro %v", id, inicio, fim, err)
		}
	}
	conferir(10, time.Time{}, time.Time{}) // a migração mantém o histórico desconhecido

	tag := "cakephp"
	artigo := entity.Article{Title: "Artigo de teste Timestamp", UserID: 7, TagString: &tag}
	if err := tabela.Save(ctx, &artigo); err != nil {
		t.Fatal(err)
	}
	created := agora
	conferir(artigo.ID, created, created)
	if artigo.Created == nil || artigo.Modified == nil || !artigo.Created.Equal(created) || !artigo.Modified.Equal(created) {
		t.Fatalf("as datas persistidas não chegaram à entidade: %+v", artigo)
	}

	agora = agora.Add(time.Minute)
	editado := artigo
	editado.Title += " editado"
	editado.TagString = nil
	if err := tabela.SaveChanges(ctx, artigo, editado); err != nil {
		t.Fatal(err)
	}
	modified := agora
	conferir(artigo.ID, created, modified)

	agora = agora.Add(time.Minute)
	if err := tabela.SaveChanges(ctx, editado, editado); err != nil {
		t.Fatal(err)
	}
	conferir(artigo.ID, created, modified)

	soTags := editado
	novaTag := "go"
	soTags.TagString = &novaTag
	if err := tabela.SaveChanges(ctx, editado, soTags); err != nil {
		t.Fatal(err)
	}
	modified = agora
	conferir(artigo.ID, created, modified)
	if atual, err := tabela.FindBySlug(ctx, artigo.Slug); err != nil || atual.TagList() != "go" {
		t.Fatalf("a edição só das tags não gravou o vínculo: %+v (%v)", atual, err)
	}

	// A falha ocorre ao inserir na junção, depois do comando que grava as datas.
	_, err = db.ExecContext(ctx, `CREATE TRIGGER bloqueia_tag_timestamp BEFORE INSERT ON articles_tags
		WHEN NEW.tag_id = 1 BEGIN SELECT RAISE(ABORT, 'vínculo bloqueado para teste'); END`)
	if err != nil {
		t.Fatal(err)
	}
	agora = agora.Add(time.Minute)
	falha := soTags
	falha.Title += " era para reverter"
	falha.TagString = &tag
	if err := tabela.SaveChanges(ctx, soTags, falha); err == nil {
		t.Fatal("esperava falha ao gravar o vínculo")
	}
	conferir(artigo.ID, created, modified)
	if atual, err := tabela.FindBySlug(ctx, artigo.Slug); err != nil || atual.Title != soTags.Title || atual.TagList() != "go" {
		t.Fatalf("o rollback mudou o artigo: %+v (%v)", atual, err)
	}

	novo := entity.Article{Title: "Timestamp com criação revertida", UserID: 7, TagString: &tag}
	if err := tabela.Save(ctx, &novo); err == nil || novo.ID != 0 || novo.Slug != "" || novo.Created != nil || novo.Modified != nil {
		t.Fatalf("a criação revertida alterou a entidade: %+v (%v)", novo, err)
	}
	var quantidade int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM articles WHERE title = ?", novo.Title).Scan(&quantidade); err != nil || quantidade != 0 {
		t.Fatalf("o artigo da criação revertida ficou no banco: %d (%v)", quantidade, err)
	}
}
