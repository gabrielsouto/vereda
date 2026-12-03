package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gabrielsouto/vereda/examples/cms/controller"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/web"
)

func registerResources(router *web.Router, articles controller.ArticlesController) {
	api := router.Scope("/api", "api:")
	resource := api.Resources("articles", "id", web.ResourceActions{
		Index: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			result, err := articles.Index(r.Context(), r.URL.Query())
			if err == nil {
				err = articleLinks(w.Header(), router, r.URL.Query(), result.Articles)
			}
			web.JSON(func(*http.Request) (controller.ArticleList, error) { return result, err }).ServeHTTP(w, r)
		}),
		View: web.JSON(web.Param("id", func(ctx context.Context, key string) (entity.Article, error) {
			return resourceArticle(ctx, articles, key)
		})),
	})
	resource.Member("article_id").Resources("tags", "id", web.ResourceActions{
		View: web.JSON(func(r *http.Request) (entity.Tag, error) {
			article, err := resourceArticle(r.Context(), articles, r.PathValue("article_id"))
			if err != nil {
				return entity.Tag{}, err
			}
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err == nil {
				for _, tag := range article.Tags {
					if tag.ID == id {
						return tag, nil
					}
				}
			}
			return entity.Tag{}, web.ErrNotFound
		}),
	})
}

func articleLinks(header http.Header, router *web.Router, query url.Values, articles []entity.Article) error {
	self, err := router.URL("api:articles:index", nil, query)
	if err != nil {
		return err
	}
	header.Set("Link", fmt.Sprintf("<%s>; rel=\"self\"", self))
	if len(articles) == 0 {
		return nil
	}
	item, err := router.URL("api:articles:view", map[string]string{"id": strconv.FormatInt(articles[0].ID, 10)}, nil)
	if err != nil {
		return err
	}
	header.Add("Link", fmt.Sprintf("<%s>; rel=\"item\"", item))
	return nil
}

func resourceArticle(ctx context.Context, articles controller.ArticlesController, key string) (entity.Article, error) {
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil || id < 1 {
		return entity.Article{}, web.ErrNotFound
	}
	table := articles.Articles
	article, err := table.Find().Contain(table.Users, table.Tags).OneBy(ctx, "id", id)
	if errors.Is(err, sql.ErrNoRows) {
		return article, web.ErrNotFound
	}
	return article, err
}
