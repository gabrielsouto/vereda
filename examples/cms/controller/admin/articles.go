package admin

import (
	"context"
	"database/sql"
	"errors"
	"net/url"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/examples/cms/policy"
	"github.com/gabrielsouto/vereda/web"
)

type ArticlesController struct{ Articles table.ArticlesTable }

type ArticleList struct {
	Articles []entity.Article `json:"articles"`
}

func (c ArticlesController) Index(ctx context.Context, _ url.Values) (ArticleList, error) {
	user, ok := web.Identity[entity.User](ctx)
	if !ok {
		return ArticleList{}, web.ErrForbidden
	}
	t := c.Articles
	articles, err := t.Find().With(t.OwnedBy(user.Email)).Contain(t.Users).OrderByID().All(ctx)
	return ArticleList{Articles: articles}, err
}

func (c ArticlesController) View(ctx context.Context, slug string) (entity.Article, error) {
	article, err := c.Articles.FindBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return article, web.ErrNotFound
	}
	if err != nil {
		return article, err
	}
	return article, policy.AuthorizeOwner(ctx, article)
}
