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
	var article entity.Article
	err := patch(&article, in, true)
	return article, err
}

// PatchEntity aplica os campos enviados a um artigo existente, como patchEntity() no Cake.
// Campos ausentes mantêm o valor atual: requirePresence('...', 'create') só vale na criação.
func (t ArticlesTable) PatchEntity(article entity.Article, in entity.ArticleInput) (entity.Article, error) {
	err := patch(&article, in, false)
	return article, err
}

func patch(a *entity.Article, in entity.ArticleInput, create bool) error {
	errs := validation.Errors{}
	title := in.Title
	switch {
	case !title.Present:
		if create {
			errs.Add("title", "_required", "Campo obrigatório")
		}
	case title.Null || (!title.Invalid && title.Value == ""):
		errs.Add("title", "_empty", "Informe o título")
	case title.Invalid:
		errs.Add("title", "scalar", "Informe um texto")
	case utf8.RuneCountInString(title.Value) < 10:
		errs.Add("title", "minLength", "O título precisa de pelo menos 10 caracteres")
	case utf8.RuneCountInString(title.Value) > 200:
		errs.Add("title", "maxLength", "O título pode ter no máximo 200 caracteres")
	default:
		a.Title = title.Value
	}
	user := in.UserID
	switch {
	case !user.Present:
		if create {
			errs.Add("user_id", "_required", "Campo obrigatório")
		}
	case user.Null:
		errs.Add("user_id", "_empty", "Informe o autor")
	case user.Invalid:
		errs.Add("user_id", "integer", "Informe um número inteiro")
	default:
		a.UserID = user.Value
	}
	return errs.Err()
}

// Save completa o slug e confere as regras de aplicação antes do INSERT, como
// beforeRules e buildRules no Cake.
func (t ArticlesTable) Save(ctx context.Context, article *entity.Article) error {
	article.Slug = slug(article.Title)
	if err := t.checkRules(ctx, *article, true); err != nil {
		return err
	}
	return t.Insert(ctx,
		orm.Column{Name: "title", Value: article.Title},
		orm.Column{Name: "slug", Value: article.Slug},
		orm.Column{Name: "user_id", Value: article.UserID},
	)
}

// SaveChanges grava só as colunas que mudaram entre before e after, como o save()
// do Cake com os campos "dirty". O slug não muda na edição, como no tutorial.
func (t ArticlesTable) SaveChanges(ctx context.Context, before, after entity.Article) error {
	if err := t.checkRules(ctx, after, false); err != nil {
		return err
	}
	var changed []orm.Column
	if after.Title != before.Title {
		changed = append(changed, orm.Column{Name: "title", Value: after.Title})
	}
	if after.UserID != before.UserID {
		changed = append(changed, orm.Column{Name: "user_id", Value: after.UserID})
	}
	return t.UpdateByID(ctx, before.ID, changed...)
}

// Delete apaga o artigo, como $this->Articles->delete($article).
func (t ArticlesTable) Delete(ctx context.Context, article entity.Article) error {
	return t.DeleteByID(ctx, article.ID)
}

// checkRules faz o papel de buildRules(): existsIn para o autor e, na criação,
// isUnique para o slug. Na edição o slug não muda, e o Cake só confere campos alterados.
func (t ArticlesTable) checkRules(ctx context.Context, article entity.Article, create bool) error {
	errs := validation.Errors{}
	if ok, err := t.RelatedExists(ctx, t.Users, article.UserID); err != nil {
		return err
	} else if !ok {
		errs.Add("user_id", "_existsIn", "Autor inexistente")
	}
	if create {
		if taken, err := t.ExistsBy(ctx, "slug", article.Slug); err != nil {
			return err
		} else if taken {
			errs.Add("slug", "_isUnique", "Já existe um artigo com este slug")
		}
	}
	return errs.Err()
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
