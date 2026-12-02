package controller

import (
	"context"
	"database/sql"
	"errors"
	"net/url"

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

// AddForm traz os dados da tela de criação, como o $this->set('users', ...) do add() no Cake.
type AddForm struct {
	Users []orm.Option
}

// LoadAddForm lista os autores do <select>, como find('list') em Users, ordenado pelo e-mail.
func (c ArticlesController) LoadAddForm(ctx context.Context) (AddForm, error) {
	users, err := c.Articles.RelatedList(ctx, c.Articles.Users, "email")
	return AddForm{Users: users}, err
}

// Location aponta para a URL do artigo criado.
func Location(a entity.Article) string {
	return "/articles/" + url.PathEscape(a.Slug)
}
