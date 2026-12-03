package main

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"strconv"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/examples/cms/policy"
	"github.com/gabrielsouto/vereda/web"
)

type accessArticles struct {
	Method   string           `json:"method"`
	Articles []entity.Article `json:"articles"`
}

type accessArticle struct {
	Method  string         `json:"method"`
	Article entity.Article `json:"article"`
}

func registerArticleAccess(mux *http.ServeMux, authn web.Auth[entity.User], users table.UsersTable, articles table.ArticlesTable) {
	basic := web.Basic(func(ctx context.Context, credential web.BasicCredentials) (entity.User, bool, error) {
		return users.IdentifyPassword(ctx, credential.Username, credential.Password)
	})
	verifyBasic := basic.Resolve
	basic.Resolve = func(r *http.Request) (entity.User, web.AuthState, error) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if len(r.Header.Values("Authorization")) > 0 && r.TLS == nil && !net.ParseIP(host).IsLoopback() {
			return entity.User{}, web.Rejected, nil
		}
		return verifyBasic(r)
	}
	require := web.RequireAPI[entity.User](`Basic realm="Vereda CMS"`)
	scope := web.NewRouter(mux).Scope("/api/access", "access:").With(
		web.Authenticate(authn.Label, basic, authn.SessionStrategy()), require,
	)
	scope.Handle("articles", "GET /articles", web.JSON(func(r *http.Request) (accessArticles, error) {
		ctx := r.Context()
		query, err := policy.ScopeOwner(ctx, articles.Find())
		if err != nil {
			return accessArticles{}, err
		}
		items, err := query.OrderByID().All(ctx)
		return accessArticles{Method: web.AuthenticationMethod(ctx), Articles: items}, err
	}))
	scope.Handle("article", "GET /articles/{id}", web.JSON(func(r *http.Request) (accessArticle, error) {
		ctx := r.Context()
		value := r.PathValue("id")
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != value {
			return accessArticle{}, web.ErrNotFound
		}
		item, err := articles.Find().OneBy(ctx, "id", id)
		if errors.Is(err, sql.ErrNoRows) {
			return accessArticle{}, web.ErrNotFound
		}
		if err != nil {
			return accessArticle{}, err
		}
		if err := policy.AuthorizeOwner(ctx, item); err != nil {
			return accessArticle{}, err
		}
		return accessArticle{Method: web.AuthenticationMethod(ctx), Article: item}, nil
	}))
}
