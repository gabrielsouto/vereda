package controller

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"example.org/vereda-cms/model/entity"
	"example.org/vereda-cms/model/table"
	"example.org/vereda/orm"
	"example.org/vereda/web"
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
	page, err := c.Articles.Find().Contain(c.Articles.Users).OrderByID().
		Paginate(ctx, articlesPaging.Request(query))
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
// Erros de validação e de regra chegam como validation.Errors e viram 422.
func (c ArticlesController) Add(ctx context.Context, in entity.ArticleInput) (entity.Article, error) {
	article, err := c.Articles.NewEntity(in)
	if err != nil {
		return article, err
	}
	if err := c.Articles.Save(ctx, &article); err != nil {
		return article, err
	}
	return c.Articles.FindBySlug(ctx, article.Slug)
}

// ArticleForm traz os dados das telas de criação e edição, como o
// $this->set(compact('article', 'users')) do add() e do edit() no Cake.
type ArticleForm struct {
	Article entity.Article
	Users   []orm.Option
}

// LoadAddForm lista os autores do <select>, como find('list') em Users, ordenado pelo e-mail.
func (c ArticlesController) LoadAddForm(ctx context.Context, _ string) (ArticleForm, url.Values, error) {
	users, err := c.Articles.RelatedList(ctx, c.Articles.Users, "email")
	return ArticleForm{Users: users}, nil, err
}

// SaveAdd liga o formulário de criação à action Add da API.
func (c ArticlesController) SaveAdd(ctx context.Context, _ string, in entity.ArticleInput) (entity.Article, error) {
	return c.Add(ctx, in)
}

// LoadEditForm busca o artigo pelo slug e preenche o formulário com os valores atuais.
func (c ArticlesController) LoadEditForm(ctx context.Context, slug string) (ArticleForm, url.Values, error) {
	article, err := c.View(ctx, slug)
	if err != nil {
		return ArticleForm{}, nil, err
	}
	users, err := c.Articles.RelatedList(ctx, c.Articles.Users, "email")
	values := url.Values{
		"title":      {article.Title},
		"user_id":    {strconv.FormatInt(article.UserID, 10)},
		"tag_string": {article.TagList()},
	}
	return ArticleForm{Article: article, Users: users}, values, err
}

// Edit segue o edit() do tutorial: findBySlug, patchEntity e save.
func (c ArticlesController) Edit(ctx context.Context, slug string, in entity.ArticleInput) (entity.Article, error) {
	article, err := c.View(ctx, slug)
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
	article, err := c.View(ctx, slug)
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
