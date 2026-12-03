package table

import "github.com/gabrielsouto/vereda/orm"

type ArticleTranslation struct {
	Title *string `json:"title"`
}

func (t ArticlesTable) Translations() orm.Translate[ArticleTranslation] {
	return orm.Translate[ArticleTranslation]{
		DB: t.DB, Root: t.Name, LockColumn: "title", Default: "pt", Fallback: "en",
		Projection: orm.Projection[ArticleTranslation]{
			Name: "articles_translations", Columns: []string{"title"},
			Targets: func(translation *ArticleTranslation) []any { return []any{&translation.Title} },
		},
		Overlay: func(target *ArticleTranslation, source ArticleTranslation) {
			if source.Title != nil {
				target.Title = source.Title
			}
		},
	}
}
