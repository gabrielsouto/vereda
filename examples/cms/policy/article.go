package policy

import (
	"context"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/web"
)

var articleOwner web.Policy[entity.User, entity.Article] = func(_ context.Context, user entity.User, article entity.Article) bool {
	return user.ID == article.UserID
}

func AuthorizeOwner(ctx context.Context, article entity.Article) error {
	return articleOwner.Authorize(ctx, article)
}
