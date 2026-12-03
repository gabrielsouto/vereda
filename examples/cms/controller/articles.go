package controller

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strings"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/web"
)

type ArticlesController struct {
	Articles table.ArticlesTable
}

// Equivale a public array $paginate = ['limit' => 20, 'maxLimit' => 100] no controller do Cake.
var articlesPaging = orm.PageSettings{Limit: 20, MaxLimit: 100}

// ArticleList é o corpo de GET /articles: o serialize ['articles', 'paging'] do Cake.
type ArticleList struct {
	Articles []entity.Article `json:"articles"`
	Paging   orm.Paging       `json:"paging"`
}

func (c ArticlesController) Index(ctx context.Context, query url.Values) (ArticleList, error) {
	articles := c.Articles
	find := articles.Find()
	if values := query["tag"]; len(values) > 0 {
		if tag := values[len(values)-1]; tag != "" {
			find = find.With(articles.Tagged(tag))
		} else {
			find = find.With(articles.Tagged())
		}
	}
	if values := query["author"]; len(values) > 0 {
		find = find.With(articles.OwnedBy(values[len(values)-1]))
	}
	page, err := find.Contain(articles.Users).OrderByID().Paginate(ctx, articlesPaging.Request(query))
	if errors.Is(err, orm.ErrPageOutOfBounds) {
		return ArticleList{}, web.ErrNotFound
	}
	return ArticleList{Articles: page.Items, Paging: page.Paging}, err
}

// TaggedList é o corpo de /articles/tagged/...: set(compact('articles', 'tags')) no Cake.
type TaggedList struct {
	Articles []entity.Article `json:"articles"`
	Tags     []string         `json:"tags"`
}

// Tagged segue a action tags() do tutorial: /articles/tagged/go/feira lista os
// artigos com alguma dessas tags; /articles/tagged lista os artigos sem tags.
func (c ArticlesController) Tagged(ctx context.Context, path string) (TaggedList, error) {
	tags := []string{}
	for _, tag := range strings.Split(path, "/") {
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	articles, err := c.Articles.FindTagged(ctx, tags)
	return TaggedList{Articles: articles, Tags: tags}, err
}

func (c ArticlesController) View(ctx context.Context, slug string) (entity.Article, error) {
	article, err := c.Articles.FindBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return article, web.ErrNotFound
	}
	return article, err
}

// Add cria o artigo e devolve a mesma leitura de View, com o autor.
// O autor é o usuário logado, como no capítulo de autenticação do tutorial:
// $article->user_id = $this->request->getAttribute('identity')->getIdentifier().
// Erros de validação e de regra chegam como validation.Errors e viram 422.
func (c ArticlesController) Add(ctx context.Context, in entity.ArticleInput) (entity.Article, error) {
	user, ok := web.Identity[entity.User](ctx)
	if !ok {
		return entity.Article{}, web.ErrForbidden
	}
	article, err := c.Articles.NewEntity(in)
	if err != nil {
		return article, err
	}
	article.UserID = user.ID
	if err := c.Articles.Save(ctx, &article); err != nil {
		return article, err
	}
	return c.Articles.FindBySlug(ctx, article.Slug)
}

// ArticleForm traz os dados das telas de criação e edição, como o
// $this->set(compact('article')) do add() e do edit() no Cake. O autor não
// aparece no formulário: é sempre o usuário logado.
type ArticleForm struct {
	Article entity.Article
}

func (c ArticlesController) LoadAddForm(ctx context.Context, _ string) (ArticleForm, url.Values, error) {
	return ArticleForm{}, nil, nil
}

// owned busca o artigo e confere se o usuário logado é o autor, como o
// $this->Authorization->authorize($article) com a ArticlePolicy do tutorial.
func (c ArticlesController) owned(ctx context.Context, slug string) (entity.Article, error) {
	article, err := c.View(ctx, slug)
	if err != nil {
		return article, err
	}
	if err := articleOwner.Authorize(ctx, article); err != nil {
		return article, err
	}
	return article, nil
}

var articleOwner web.Policy[entity.User, entity.Article] = func(_ context.Context, user entity.User, article entity.Article) bool {
	return user.ID == article.UserID
}

// SaveAdd liga o formulário de criação à action Add da API.
func (c ArticlesController) SaveAdd(ctx context.Context, _ string, in entity.ArticleInput) (entity.Article, error) {
	return c.Add(ctx, in)
}

// LoadEditForm busca o artigo pelo slug e preenche o formulário com os valores atuais.
func (c ArticlesController) LoadEditForm(ctx context.Context, slug string) (ArticleForm, url.Values, error) {
	article, err := c.owned(ctx, slug)
	if err != nil {
		return ArticleForm{}, nil, err
	}
	values := url.Values{
		"title":      {article.Title},
		"tag_string": {article.TagList()},
	}
	return ArticleForm{Article: article}, values, nil
}

// Edit segue o edit() do tutorial: findBySlug, patchEntity e save.
func (c ArticlesController) Edit(ctx context.Context, slug string, in entity.ArticleInput) (entity.Article, error) {
	article, err := c.owned(ctx, slug)
	if err != nil {
		return article, err
	}
	patched, err := c.Articles.PatchEntity(article, in)
	if err != nil {
		return patched, err
	}
	return patched, c.Articles.SaveChanges(ctx, article, patched)
}

// Delete segue o delete() do tutorial e devolve a mensagem do Flash.
func (c ArticlesController) Delete(ctx context.Context, slug string) (string, error) {
	article, err := c.owned(ctx, slug)
	if err != nil {
		return "", err
	}
	if err := c.Articles.Delete(ctx, article); err != nil {
		return "", err
	}
	return "O artigo " + article.Title + " foi excluído.", nil
}

// Location aponta para a URL do artigo criado.
func Location(a entity.Article) string {
	return "/articles/" + url.PathEscape(a.Slug)
}
