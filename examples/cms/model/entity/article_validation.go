package entity

import "github.com/gabrielsouto/vereda/validation"

type ArticleImportEntry struct {
	Title    validation.Field[string] `json:"title"`
	SourceID validation.Field[string] `json:"source_id"`
}

type ArticleValidationInput struct {
	Title        validation.Field[string]                                 `json:"title"`
	RevisionNote validation.Field[string]                                 `json:"revision_note"`
	Source       validation.Field[string]                                 `json:"source"`
	Entries      validation.Field[[]validation.Field[ArticleImportEntry]] `json:"entries"`
}
