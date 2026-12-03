package policy

import (
	"context"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/web"
)

var articleOwner = web.ScopedPolicy[entity.User, entity.Article, orm.Query[entity.Article]]{
	Policy: func(_ context.Context, user entity.User, article entity.Article) bool {
		return user.ID == article.UserID
	},
	Scope: func(_ context.Context, user entity.User, query orm.Query[entity.Article]) orm.Query[entity.Article] {
		return query.Where(orm.Condition{SQL: "{this}.user_id = ?", Args: []any{user.ID}})
	},
}

func AuthorizeOwner(ctx context.Context, article entity.Article) error {
	return articleOwner.Authorize(ctx, article)
}

func ScopeOwner(ctx context.Context, query orm.Query[entity.Article]) (orm.Query[entity.Article], error) {
	return articleOwner.ApplyScope(ctx, query)
}
