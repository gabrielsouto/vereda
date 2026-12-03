package controller

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/examples/cms/policy"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/web"
)

type TranslationsController struct{ Articles table.ArticlesTable }

type TranslatedArticle struct {
	ID           int64                               `json:"id"`
	Title        string                              `json:"title"`
	Translations map[string]table.ArticleTranslation `json:"translations"`
}

type TranslationInput struct {
	Slug         string                       `json:"slug"`
	Translations map[string]TranslationFields `json:"translations"`
}

type TranslationFields struct {
	Title validation.Field[string] `json:"title"`
}

type TranslationSaved struct {
	ID int64 `json:"id"`
}

var localeName = regexp.MustCompile(`^[a-z]{2}(_[A-Z]{2})?$`)

func (c TranslationsController) Read(r *http.Request) (TranslatedArticle, error) {
	ctx := r.Context()
	q := r.URL.Query()
	t := c.Articles.Translations()
	locale := q.Get("locale")
	if locale == "" {
		locale = t.Default
	}
	var include []string
	if raw := q.Get("include"); raw != "" {
		include = strings.Split(raw, ",")
	}
	for _, name := range append(slices.Clone(include), locale) {
		if !localeName.MatchString(name) {
			return TranslatedArticle{}, translationError("locale", "Idioma inválido")
		}
	}
	article, err := c.article(ctx, r.PathValue("slug"))
	if err != nil {
		return TranslatedArticle{}, err
	}
	translations, err := t.Load(ctx, article.ID, append(slices.Clone(include), locale, t.Fallback)...)
	if err != nil {
		return TranslatedArticle{}, err
	}
	localized, err := t.Resolve(table.ArticleTranslation{Title: &article.Title}, translations, locale)
	if err != nil {
		return TranslatedArticle{}, err
	}
	requested := make(map[string]table.ArticleTranslation)
	for _, name := range include {
		if value, ok := translations[name]; ok {
			requested[name] = value
		}
	}
	return TranslatedArticle{ID: article.ID, Title: *localized.Title, Translations: requested}, nil
}

func (c TranslationsController) Save(ctx context.Context, in TranslationInput) (TranslationSaved, error) {
	article, err := c.article(ctx, in.Slug)
	if err != nil {
		return TranslationSaved{}, err
	}
	if err := policy.AuthorizeOwner(ctx, article); err != nil {
		return TranslationSaved{}, err
	}
	if len(in.Translations) == 0 {
		return TranslationSaved{}, translationError("translations", "Informe as traduções")
	}
	t := c.Articles.Translations()
	changes := make(map[string][]orm.Column, len(in.Translations))
	for _, locale := range slices.Sorted(maps.Keys(in.Translations)) {
		if !localeName.MatchString(locale) || locale == t.Default {
			return TranslationSaved{}, translationError("locale", "Idioma inválido")
		}
		localized, err := c.Articles.NewEntity(entity.ArticleInput{Title: in.Translations[locale].Title})
		if err != nil {
			return TranslationSaved{}, err
		}
		changes[locale] = []orm.Column{{Name: "title", Value: localized.Title}}
	}
	err = t.Save(ctx, article.ID, changes)
	if errors.Is(err, sql.ErrNoRows) {
		err = web.ErrNotFound
	}
	return TranslationSaved{ID: article.ID}, err
}

func (c TranslationsController) article(ctx context.Context, slug string) (entity.Article, error) {
	article, err := c.Articles.Find().OneBy(ctx, "slug", slug)
	if errors.Is(err, sql.ErrNoRows) {
		err = web.ErrNotFound
	}
	return article, err
}

func translationError(field, message string) error {
	errs := validation.Errors{}
	errs.Add(field, "translation", message)
	return errs
}
