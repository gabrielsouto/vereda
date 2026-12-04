package table

import (
	"context"
	"errors"
	"log"
	"strings"
	"unicode/utf8"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/text"
	"github.com/gabrielsouto/vereda/validation"
)

type ArticlesTable struct {
	orm.Table[entity.Article]
	Users orm.BelongsTo[entity.Article]
	Tags  orm.BelongsToMany[entity.Article, entity.Tag]
	// TagsTable lê e cria tags ao salvar um artigo, como $this->Tags no Cake.
	TagsTable orm.Table[entity.Tag]
	// Cache, quando presente, tem o grupo articles limpo depois de cada
	// commit, como o afterSaveCommit e o afterDeleteCommit da referência.
	Cache *cache.Cache
}

func (t ArticlesTable) FindBySlug(ctx context.Context, slug string) (entity.Article, error) {
	return t.Find().Contain(t.Users, t.Tags).OneBy(ctx, "slug", slug)
}

// Tagged seleciona artigos com alguma das tags ou, sem argumentos, artigos sem tags.
func (t ArticlesTable) Tagged(tags ...string) orm.Finder[entity.Article] {
	if len(tags) == 0 {
		return func(q orm.Query[entity.Article]) orm.Query[entity.Article] {
			return q.Where(t.Tags.NotMatching())
		}
	}
	values := make([]any, len(tags))
	for i, tag := range tags {
		values[i] = tag
	}
	condition := t.Tags.Matching("title", values...)
	return func(q orm.Query[entity.Article]) orm.Query[entity.Article] {
		return q.Where(condition)
	}
}

// OwnedBy filtra pelo e-mail do autor sem exigir que a consulta carregue Users.
func (t ArticlesTable) OwnedBy(email string) orm.Finder[entity.Article] {
	return func(q orm.Query[entity.Article]) orm.Query[entity.Article] {
		return q.Where(orm.Condition{
			SQL:  "{this}.user_id IN (SELECT id FROM users WHERE email = ?)",
			Args: []any{email},
		})
	}
}

func (t ArticlesTable) FindTagged(ctx context.Context, tags []string) ([]entity.Article, error) {
	return t.Find().With(t.Tagged(tags...)).Contain(t.Users, t.Tags).OrderByID().All(ctx)
}

// NewEntity confere os dados da requisição, como newEntity() com validationDefault() no Cake.
// Em cada campo, a primeira regra que falha encerra a verificação daquele campo.
func (t ArticlesTable) NewEntity(in entity.ArticleInput) (entity.Article, error) {
	var article entity.Article
	err := patch(&article, in, validation.Create)
	return article, err
}

// PatchEntity aplica os campos enviados a um artigo existente, como patchEntity() no Cake.
// Campos ausentes mantêm o valor atual: requirePresence('...', 'create') só vale na criação.
func (t ArticlesTable) PatchEntity(article entity.Article, in entity.ArticleInput) (entity.Article, error) {
	err := patch(&article, in, validation.Update)
	return article, err
}

var articleTitle = validation.FieldRules[string]{
	RequiredOnCreate: "Campo obrigatório",
	NotEmpty:         "Informe o título",
	Empty:            func(value string) bool { return value == "" },
	TypeRule:         "scalar",
	TypeMessage:      "Informe um texto",
	StopOnFailure:    true,
	Rules: []validation.ValueRule[string]{
		{Name: "minLength", Message: "O título precisa de pelo menos 10 caracteres", Accept: func(value string) bool {
			return utf8.RuneCountInString(value) >= 10
		}},
		{Name: "maxLength", Message: "O título pode ter no máximo 200 caracteres", Accept: func(value string) bool {
			return utf8.RuneCountInString(value) <= 200
		}},
	},
}

func patch(a *entity.Article, in entity.ArticleInput, op validation.Operation) error {
	errs := validation.Errors{}
	if articleTitle.Validate(errs, "title", in.Title, op) {
		a.Title = in.Title.Value
	}
	// tag_string é um campo virtual, como no tutorial: só a presença importa.
	if in.TagString.Present && !in.TagString.Invalid {
		s := in.TagString.Value
		a.TagString = &s
	}
	return errs.Err()
}

// Save completa o slug, confere as regras e grava o artigo e as tags numa
// transação, como beforeRules, buildRules, beforeSave e o save() atômico do Cake.
func (t ArticlesTable) Save(ctx context.Context, article *entity.Article) error {
	draft := *article
	draft.Slug = slug(draft.Title)
	plan := t.articlePlan()
	plan.Rules = func(ctx context.Context, db orm.Queryer, draft *entity.Article) error {
		return t.withDB(db).checkRules(ctx, *draft, true)
	}
	plan.Save = func(ctx context.Context, db orm.Queryer, draft *entity.Article) error {
		tx := t.withDB(db)
		err := tx.Insert(ctx,
			orm.Column{Name: "title", Value: draft.Title},
			orm.Column{Name: "slug", Value: draft.Slug},
			orm.Column{Name: "user_id", Value: draft.UserID},
		)
		if err != nil {
			return err
		}
		// O INSERT não devolve o id; a releitura pelo slug, que é único, o traz.
		saved, err := tx.Find().OneBy(ctx, "slug", draft.Slug)
		if err != nil {
			return err
		}
		draft.ID = saved.ID
		draft.Created, draft.Modified = saved.Created, saved.Modified
		return nil
	}
	plan.AfterSave = func(ctx context.Context, db orm.Queryer, draft *entity.Article) error {
		return articleCount.Refresh(ctx, db, draft.UserID)
	}
	saved, err := t.Table.SaveGraph(ctx, draft, plan)
	var committed *orm.PostCommitError
	if err == nil || errors.As(err, &committed) {
		*article = saved
	}
	return err
}

// SaveChanges grava só as colunas que mudaram entre before e after, como o save()
// do Cake com os campos "dirty". O slug não muda na edição, como no tutorial.
func (t ArticlesTable) SaveChanges(ctx context.Context, before, after entity.Article) error {
	plan := t.articlePlan()
	plan.Rules = func(ctx context.Context, db orm.Queryer, after *entity.Article) error {
		return t.withDB(db).checkRules(ctx, *after, false)
	}
	plan.Save = func(ctx context.Context, db orm.Queryer, after *entity.Article) error {
		tx := t.withDB(db)
		var changed []orm.Column
		if after.Title != before.Title {
			changed = append(changed, orm.Column{Name: "title", Value: after.Title})
		}
		if after.UserID != before.UserID {
			changed = append(changed, orm.Column{Name: "user_id", Value: after.UserID})
		}
		if len(changed) == 0 && after.TagString != nil && tx.Timestamp != nil {
			changed = append(changed, tx.Timestamp.Modified())
		}
		return tx.UpdateByID(ctx, before.ID, changed...)
	}
	if before.UserID != after.UserID {
		plan.AfterSave = func(ctx context.Context, db orm.Queryer, draft *entity.Article) error {
			return articleCount.Refresh(ctx, db, before.UserID, draft.UserID)
		}
	}
	_, err := t.Table.SaveGraph(ctx, after, plan)
	return err
}

// Delete apaga o artigo, como $this->Articles->delete($article). As ligações
// com tags saem pelo ON DELETE CASCADE de articles_tags.
func (t ArticlesTable) Delete(ctx context.Context, article entity.Article) error {
	_, err := orm.SaveGraph(ctx, t.DB, article, orm.SavePlan[entity.Article]{
		Save: func(ctx context.Context, db orm.Queryer, article *entity.Article) error {
			return t.withDB(db).DeleteByID(ctx, article.ID)
		},
		AfterSave: func(ctx context.Context, db orm.Queryer, article *entity.Article) error {
			return articleCount.Refresh(ctx, db, article.UserID)
		},
		AfterCommit: t.invalidate,
	})
	return err
}

// invalidate roda só depois do commit: um rollback mantém o resultado já
// guardado, que continua valendo. Uma falha do cache não desfaz a gravação.
func (t ArticlesTable) invalidate(ctx context.Context, _ entity.Article) {
	if t.Cache == nil {
		return
	}
	if err := t.Cache.ClearGroup(ctx, "articles"); err != nil {
		log.Printf("cache: %v", err)
	}
}

var articleCount = orm.CounterCache{
	Owners: "users", Column: "article_count", Dependents: "articles", ForeignKey: "user_id",
}

// RebuildCounters recompõe a contagem de artigos da associação Users.
func (t ArticlesTable) RebuildCounters(ctx context.Context, limit, page int) error {
	return articleCount.Rebuild(ctx, t.DB, t.Dialect, limit, page)
}

func (t ArticlesTable) articlePlan() orm.SavePlan[entity.Article] {
	return orm.SavePlan[entity.Article]{
		AfterCommit: t.invalidate,
		Associations: []func(context.Context, orm.Queryer, *entity.Article) error{
			func(ctx context.Context, db orm.Queryer, article *entity.Article) error {
				return t.withDB(db).saveTags(ctx, *article)
			},
		},
	}
}

// saveTags segue o _buildTags() do tutorial: separa tag_string por vírgulas,
// reaproveita as tags que já existem e cria as novas. Só age quando o campo
// virtual veio na requisição; vazio, ele remove todas as tags do artigo.
func (t ArticlesTable) saveTags(ctx context.Context, article entity.Article) error {
	if article.TagString == nil {
		return nil
	}
	var titles []string
	for _, part := range strings.Split(*article.TagString, ",") {
		title := strings.TrimSpace(part)
		if title == "" || containsFold(titles, title) {
			continue
		}
		titles = append(titles, title)
	}
	ids := make([]int64, 0, len(titles))
	if len(titles) > 0 {
		lowered := make([]any, len(titles))
		for i, title := range titles {
			lowered[i] = strings.ToLower(title)
		}
		marks := strings.TrimSuffix(strings.Repeat("?, ", len(titles)), ", ")
		// LOWER dos dois lados: "Go" reaproveita "go" no SQLite e no SQL Server.
		existing, err := t.TagsTable.Find().
			Where(orm.Condition{SQL: "LOWER({this}.title) IN (" + marks + ")", Args: lowered}).All(ctx)
		if err != nil {
			return err
		}
		for _, title := range titles {
			id, found := int64(0), false
			for _, tag := range existing {
				if strings.EqualFold(tag.Title, title) {
					id, found = tag.ID, true
					break
				}
			}
			if !found {
				if err := t.TagsTable.Insert(ctx, orm.Column{Name: "title", Value: title}); err != nil {
					return err
				}
				created, err := t.TagsTable.Find().OneBy(ctx, "title", title)
				if err != nil {
					return err
				}
				id = created.ID
			}
			ids = append(ids, id)
		}
	}
	return t.Tags.Link(ctx, t.DB, article.ID, ids)
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

// checkRules faz o papel de buildRules(): existsIn para o autor e, na criação,
// isUnique para o slug. Na edição o slug não muda, e o Cake só confere campos alterados.
func (t ArticlesTable) checkRules(ctx context.Context, article entity.Article, create bool) error {
	checks := []validation.Check{
		t.ExistsIn("user_id", article.UserID, t.Users.Name, "_existsIn", "Autor inexistente"),
	}
	if create {
		checks = append(checks, t.Unique("slug", article.Slug, nil, "_isUnique", "Já existe um artigo com este slug"))
	}
	return validation.CheckAll(ctx, checks...)
}

// withDB devolve a mesma Table ligada a outra conexão, como a transação de Save.
func (t ArticlesTable) withDB(db orm.Queryer) ArticlesTable {
	t.Table.DB = db
	t.TagsTable.DB = db
	return t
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
		Columns: []string{"id", "title", "slug", "user_id", "created", "modified"},
		Targets: func(a *entity.Article) []any {
			return []any{&a.ID, &a.Title, &a.Slug, &a.UserID, &a.Created, &a.Modified}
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
	tags := orm.Projection[entity.Tag]{
		Name:    "tags",
		Columns: []string{"id", "title"},
		Targets: func(t *entity.Tag) []any { return []any{&t.ID, &t.Title} },
	}
	return ArticlesTable{
		Table: orm.Table[entity.Article]{DB: db, Dialect: dialect, Timestamp: &orm.Timestamp{}, Projection: articles},
		Users: orm.BelongsTo[entity.Article]{ForeignKey: "user_id", Projection: users},
		Tags: orm.BelongsToMany[entity.Article, entity.Tag]{
			Through: "articles_tags", ForeignKey: "article_id", TargetForeignKey: "tag_id",
			Target: tags, Sort: "title",
			ID:  func(a *entity.Article) int64 { return a.ID },
			Set: func(a *entity.Article, tags []entity.Tag) { a.Tags = tags },
		},
		TagsTable: orm.Table[entity.Tag]{DB: db, Dialect: dialect, Projection: tags},
	}
}
