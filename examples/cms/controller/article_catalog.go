package controller

import (
	"context"

	"github.com/gabrielsouto/vereda/examples/cms/model/table"
)

// CatalogLabels é a dependência que formata os títulos para o catálogo.
type CatalogLabels interface{ Label(string) string }

type ArticleCatalogController struct {
	Articles    *table.ArticlesTable
	LiaArticles *table.ArticlesTable
	Labels      CatalogLabels
}

type CatalogArticle struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type ArticleCatalog struct {
	Articles    []CatalogArticle `json:"articles"`
	LiaArticles []CatalogArticle `json:"lia_articles"`
}

func (c ArticleCatalogController) Index(ctx context.Context) (ArticleCatalog, error) {
	all, err := c.list(ctx, c.Articles)
	if err != nil {
		return ArticleCatalog{}, err
	}
	lia, err := c.list(ctx, c.LiaArticles)
	return ArticleCatalog{Articles: all, LiaArticles: lia}, err
}

func (c ArticleCatalogController) list(ctx context.Context, repository *table.ArticlesTable) ([]CatalogArticle, error) {
	rows, err := repository.Find().OrderByID().All(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]CatalogArticle, 0, len(rows))
	for _, row := range rows {
		result = append(result, CatalogArticle{ID: row.ID, Title: c.Labels.Label(row.Title)})
	}
	return result, nil
}
