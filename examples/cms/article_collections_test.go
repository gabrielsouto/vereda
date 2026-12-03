package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/examples/cms/controller"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

type collectionQueryCounter struct {
	orm.Queryer
	count int
}

func (db *collectionQueryCounter) QueryContext(ctx context.Context, statement string, args ...any) (*sql.Rows, error) {
	db.count++
	return db.Queryer.QueryContext(ctx, statement, args...)
}

func TestColecoesDeArtigos(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	counted := &collectionQueryCounter{Queryer: db}
	mux := routes(counted, orm.SQLite)
	first := controller.ArticleDigest{ID: 10, Title: "Primeira pauta", Author: "lia@example.org"}
	second := controller.ArticleDigest{ID: 20, Title: "Mapa da feira", Author: "rui@example.org"}
	third := controller.ArticleDigest{ID: 30, Title: "Notas de campo", Author: "lia@example.org"}
	for _, tc := range []struct {
		query string
		want  controller.ArticleCollections
		sql   int
	}{
		{"", controller.ArticleCollections{
			ByAuthor:   map[string][]controller.ArticleDigest{first.Author: {first, third}, second.Author: {second}},
			ByID:       map[int64]controller.ArticleDigest{10: first, 20: second, 30: third},
			AuthorByID: map[int64]string{10: first.Author, 20: second.Author, 30: third.Author},
			Totals:     controller.ArticleTotals{Count: 3, TitleChars: 41},
		}, 1},
		{"?take=1", controller.ArticleCollections{
			ByAuthor:   map[string][]controller.ArticleDigest{first.Author: {first}},
			ByID:       map[int64]controller.ArticleDigest{10: first},
			AuthorByID: map[int64]string{10: first.Author},
			Totals:     controller.ArticleTotals{Count: 1, TitleChars: 14},
		}, 1},
		{"?take=0", controller.ArticleCollections{
			ByAuthor:   map[string][]controller.ArticleDigest{},
			ByID:       map[int64]controller.ArticleDigest{},
			AuthorByID: map[int64]string{},
		}, 0},
	} {
		t.Run("GET /article-collections"+tc.query, func(t *testing.T) {
			counted.count = 0
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/article-collections"+tc.query, nil))
			var got controller.ArticleCollections
			if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != http.StatusOK || err != nil {
				t.Fatalf("HTTP %d, %s, %v", w.Code, w.Body, err)
			}
			if !reflect.DeepEqual(got, tc.want) || counted.count != tc.sql {
				t.Fatalf("resposta = %+v, consultas = %d, esperava %+v e %d", got, counted.count, tc.want, tc.sql)
			}
		})
	}
	counted.count = 0
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/article-collections?take=-1", nil))
	if w.Code != http.StatusUnprocessableEntity || counted.count != 0 {
		t.Fatalf("limite negativo: HTTP %d, consultas = %d", w.Code, counted.count)
	}
}

func TestIterDeArtigosFechaCursorEPropagaErroDeScan(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	counted := &collectionQueryCounter{Queryer: db}
	articles := table.NewArticles(counted, orm.SQLite)
	targets := articles.Targets
	scans := 0
	articles.Targets = func(item *entity.Article) []any {
		scans++
		if scans%3 == 0 {
			return nil // Força erro na terceira linha.
		}
		return targets(item)
	}
	sequence := articles.Find().Contain(articles.Users).OrderByID().Iter(ctx)
	if counted.count != 0 {
		t.Fatalf("abriu %d consultas sem iniciar o consumo", counted.count)
	}
	var ids []int64
	for article, err := range sequence {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, article.ID)
		if len(ids) == 2 {
			break
		}
	}
	if !slices.Equal(ids, []int64{10, 20}) || scans != 2 || counted.count != 1 || db.Stats().InUse != 0 {
		t.Fatalf("consumo parcial = %v, scans = %d, consultas = %d, conexões em uso = %d", ids, scans, counted.count, db.Stats().InUse)
	}
	scans = 0
	ids = nil
	failures := 0
	for article, err := range sequence {
		if err != nil {
			failures++
			continue
		}
		ids = append(ids, article.ID)
	}
	if !slices.Equal(ids, []int64{10, 20}) || scans != 3 || failures != 1 || counted.count != 2 || db.Stats().InUse != 0 {
		t.Fatalf("consumo até erro = %v, scans = %d, erros = %d, consultas = %d, conexões em uso = %d", ids, scans, failures, counted.count, db.Stats().InUse)
	}

	articles.Targets = targets
	firstID, tags := int64(0), 0
	for article, err := range articles.Find().Contain(articles.Tags).OrderByID().Iter(ctx) {
		if err != nil {
			t.Fatal(err)
		}
		firstID, tags = article.ID, len(article.Tags)
		break
	}
	if firstID != 10 || tags != 2 || counted.count != 4 || db.Stats().InUse != 0 {
		t.Fatalf("associação em lote = %d com %d tags, consultas = %d, conexões em uso = %d", firstID, tags, counted.count, db.Stats().InUse)
	}
}

func TestIterDoSelectComProjecaoTipada(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	counted := &collectionQueryCounter{Queryer: db}
	column := orm.Col("articles.id")
	sequence := orm.Select(counted, "articles", func(id *int64) []any { return []any{id} }, column).
		OrderBy(column, true).Iter(t.Context())
	if counted.count != 0 {
		t.Fatalf("abriu %d consultas sem iniciar o SELECT", counted.count)
	}
	var got int64
	for id, err := range sequence {
		if err != nil {
			t.Fatal(err)
		}
		got = id
		break
	}
	if got != 30 || counted.count != 1 || db.Stats().InUse != 0 {
		t.Fatalf("primeiro ID = %d, consultas = %d, conexões em uso = %d", got, counted.count, db.Stats().InUse)
	}
}
