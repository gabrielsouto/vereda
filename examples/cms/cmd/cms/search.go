package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/search"
)

type searchArticle struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	UserID int64  `json:"user_id"`
}

var articleMapping = search.Mapping{Dynamic: "strict", Properties: map[string]search.Field{
	"id": {Type: "long"}, "title": {Type: "text"}, "user_id": {Type: "long"},
}}

func registerSearch(app *console.Program) error {
	return app.Register(console.Command{
		Name: "search catalog", Summary: "Indexa e pesquisa artigos no Elasticsearch.",
		Arguments: []console.Argument{{Name: "action", Required: true, Choices: []string{"rebuild", "put", "delete", "find"}}},
		Options: []console.Option{
			{Name: "index", Help: "Nome físico novo para rebuild"}, {Name: "id", Help: "ID para put ou delete"},
			{Name: "title", Help: "Título para put"}, {Name: "user", Help: "Autor do artigo em put ou filtro em find"},
			{Name: "query", Help: "Busca por título"}, {Name: "sort", Default: "asc", Choices: []string{"asc", "desc"}},
			{Name: "page", Default: "1"}, {Name: "limit", Default: "20"},
		},
		Run: runSearch,
	})
}

func runSearch(ctx context.Context, in *console.Invocation) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client, err := search.New(os.Getenv("CMS_ELASTICSEARCH_URL"), nil)
	if err != nil {
		return err
	}
	index, err := search.OpenIndex[searchArticle](client, os.Getenv("CMS_ELASTICSEARCH_ALIAS"))
	if err != nil {
		return err
	}
	switch in.Argument("action") {
	case "rebuild":
		return rebuildArticles(ctx, index, in.Option("index"))
	case "put", "delete":
		id, err := positive(in.Option("id"))
		if err != nil {
			return err
		}
		key := strconv.FormatInt(id, 10)
		if in.Argument("action") == "delete" {
			return index.Delete(ctx, key)
		}
		user, err := positive(in.Option("user"))
		if err != nil {
			return err
		}
		if in.Option("title") == "" {
			return fmt.Errorf("informe --title")
		}
		return index.Put(ctx, key, searchArticle{id, in.Option("title"), user})
	default:
		return findArticles(ctx, in, index)
	}
}

func positive(raw string) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 || strconv.FormatInt(n, 10) != raw {
		return 0, fmt.Errorf("inteiro positivo inválido %q", raw)
	}
	return n, nil
}

func rebuildArticles(ctx context.Context, index search.Index[searchArticle], physical string) error {
	db, err := data.Open(ctx)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	articles, err := table.NewArticles(db.Queries, db.Dialect).Find().OrderByID().All(ctx)
	if err != nil {
		return err
	}
	records := make([]search.Record[searchArticle], 0, len(articles))
	for _, article := range articles {
		records = append(records, search.Record[searchArticle]{ID: strconv.FormatInt(article.ID, 10),
			Document: searchArticle{article.ID, article.Title, article.UserID}})
	}
	return index.Rebuild(ctx, physical, articleMapping, records)
}

func findArticles(ctx context.Context, in *console.Invocation, index search.Index[searchArticle]) error {
	page, pageErr := positive(in.Option("page"))
	limit, limitErr := positive(in.Option("limit"))
	if pageErr != nil || limitErr != nil || limit > 100 || page > 10000/limit {
		return fmt.Errorf("paginação inválida")
	}
	boolQuery := map[string]any{}
	if q := in.Option("query"); q != "" {
		boolQuery["must"] = map[string]any{"match": map[string]string{"title": q}}
	}
	if in.Option("user") != "" {
		user, err := positive(in.Option("user"))
		if err != nil {
			return err
		}
		boolQuery["filter"] = map[string]any{"term": map[string]int64{"user_id": user}}
	}
	result, err := index.Search(ctx, search.Request{Query: map[string]any{"bool": boolQuery},
		From: int((page - 1) * limit), Size: int(limit), Sort: []map[string]string{{"id": in.Option("sort")}}})
	if err != nil {
		return err
	}
	return json.NewEncoder(in.Out()).Encode(result)
}
