package table

import (
	"context"
	"strings"
	"unicode/utf8"

	"example.org/vereda-cms/model/entity"
	"example.org/vereda/orm"
	"example.org/vereda/text"
	"example.org/vereda/validation"
)

type ArticlesTable struct {
	orm.Table[entity.Article]
	Users orm.BelongsTo[entity.Article]
}

func (t ArticlesTable) FindBySlug(ctx context.Context, slug string) (entity.Article, error) {
	return t.Find().Contain(t.Users).OneBy(ctx, "slug", slug)
}

// NewEntity confere os dados da requisição, como newEntity() com validationDefault() no Cake.
// Em cada campo, a primeira regra que falha encerra a verificação daquele campo.
func (t ArticlesTable) NewEntity(in entity.ArticleInput) (entity.Article, error) {
	errs := validation.Errors{}
	title := in.Title
	switch {
	case !title.Present:
		errs.Add("title", "_required", "Campo obrigatório")
	case title.Null || (!title.Invalid && title.Value == ""):
		errs.Add("title", "_empty", "Informe o título")
	case title.Invalid:
		errs.Add("title", "scalar", "Informe um texto")
	case utf8.RuneCountInString(title.Value) < 10:
		errs.Add("title", "minLength", "O título precisa de pelo menos 10 caracteres")
	case utf8.RuneCountInString(title.Value) > 200:
		errs.Add("title", "maxLength", "O título pode ter no máximo 200 caracteres")
	}
	user := in.UserID
	switch {
	case !user.Present:
		errs.Add("user_id", "_required", "Campo obrigatório")
	case user.Null:
		errs.Add("user_id", "_empty", "Informe o autor")
	case user.Invalid:
		errs.Add("user_id", "integer", "Informe um número inteiro")
	}
	return entity.Article{Title: title.Value, UserID: user.Value}, errs.Err()
}

// Save completa o slug e confere as regras de aplicação antes do INSERT, como
// beforeRules e buildRules no Cake.
func (t ArticlesTable) Save(ctx context.Context, article *entity.Article) error {
	article.Slug = slug(article.Title)

	errs := validation.Errors{}
	if ok, err := t.RelatedExists(ctx, t.Users, article.UserID); err != nil {
		return err
	} else if !ok {
		errs.Add("user_id", "_existsIn", "Autor inexistente")
	}
	if taken, err := t.ExistsBy(ctx, "slug", article.Slug); err != nil {
		return err
	} else if taken {
		errs.Add("slug", "_isUnique", "Já existe um artigo com este slug")
	}
	if err := errs.Err(); err != nil {
		return err
	}

	return t.Insert(ctx,
		orm.Column{Name: "title", Value: article.Title},
		orm.Column{Name: "slug", Value: article.Slug},
		orm.Column{Name: "user_id", Value: article.UserID},
	)
}

// slug segue substr(strtolower(Text::slug($title)), 0, 191): o tamanho da coluna.
// Letras acima de U+7FFF sobrevivem ao Text::slug; o corte descarta um caractere partido ao meio.
func slug(title string) string {
	s := strings.ToLower(text.Slug(title))
	if len(s) > 191 {
		s = strings.ToValidUTF8(s[:191], "")
	}
	return s
}

func NewArticles(db orm.Queryer, dialect orm.Dialect) ArticlesTable {
	articles := orm.Projection[entity.Article]{
		Name:    "articles",
		Columns: []string{"id", "title", "slug", "user_id"},
		Targets: func(a *entity.Article) []any {
			return []any{&a.ID, &a.Title, &a.Slug, &a.UserID}
		},
	}
	users := orm.Projection[entity.Article]{
		Name:    "users",
		Columns: []string{"id", "email"},
		Targets: func(a *entity.Article) []any {
			a.User = new(entity.User)
			return []any{&a.User.ID, &a.User.Email}
		},
	}
	return ArticlesTable{
		Table: orm.Table[entity.Article]{DB: db, Dialect: dialect, Projection: articles},
		Users: orm.BelongsTo[entity.Article]{ForeignKey: "user_id", Projection: users},
	}
}
