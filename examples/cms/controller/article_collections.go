package controller

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gabrielsouto/vereda/collection"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/validation"
)

type ArticleCollectionsController struct{ Articles table.ArticlesTable }

type ArticleDigest struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Author string `json:"author"`
}

type ArticleTotals struct {
	Count      int `json:"count"`
	TitleChars int `json:"title_chars"`
}

type ArticleCollections struct {
	ByAuthor   map[string][]ArticleDigest `json:"by_author"`
	ByID       map[int64]ArticleDigest    `json:"by_id"`
	AuthorByID map[int64]string           `json:"author_by_id"`
	Totals     ArticleTotals              `json:"totals"`
}

func (c ArticleCollectionsController) Index(ctx context.Context, params url.Values) (ArticleCollections, error) {
	take := 100
	if params.Has("take") {
		raw := params.Get("take")
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > take || strings.Trim(raw, "0123456789") != "" {
			errs := validation.Errors{}
			errs.Add("take", "range", "Informe um inteiro entre 0 e 100")
			return ArticleCollections{}, errs
		}
		take = value
	}

	query := c.Articles.Find().Contain(c.Articles.Users).OrderByID()
	selected := collection.Take(query.Iter(ctx), take)
	items, err := collection.Collect(collection.Map(selected, func(article entity.Article) (ArticleDigest, error) {
		digest := ArticleDigest{ID: article.ID, Title: article.Title}
		if article.User != nil {
			digest.Author = article.User.Email
		}
		return digest, nil
	}))
	if err != nil {
		return ArticleCollections{}, err
	}

	// As quatro operações percorrem a mesma slice carregada em uma consulta.
	sequence := collection.FromSlice(items)
	author := func(item ArticleDigest) string { return item.Author }
	id := func(item ArticleDigest) int64 { return item.ID }
	groups, groupErr := collection.GroupBy(sequence, author)
	index, indexErr := collection.IndexBy(sequence, id)
	authors, combineErr := collection.Combine(sequence, id, author)
	totals, reduceErr := collection.Reduce(sequence, ArticleTotals{}, func(total ArticleTotals, item ArticleDigest) ArticleTotals {
		total.Count++
		total.TitleChars += utf8.RuneCountInString(item.Title)
		return total
	})
	err = errors.Join(groupErr, indexErr, combineErr, reduceErr)
	if err != nil {
		return ArticleCollections{}, err
	}
	return ArticleCollections{ByAuthor: groups, ByID: index, AuthorByID: authors, Totals: totals}, nil
}
