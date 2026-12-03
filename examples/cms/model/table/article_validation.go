package table

import (
	"regexp"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/validation"
)

type articleValidationData struct {
	entity.ArticleValidationInput
	previousTitle string
}

var sourceCode = regexp.MustCompile(`^[A-Z]+-[0-9]+$`)

var sourceCodeRules = validation.FieldRules[string]{
	RequiredOnCreate: "Campo obrigatório",
	NotEmpty:         "Informe o código de origem",
	Empty:            func(value string) bool { return value == "" },
	TypeRule:         "scalar",
	TypeMessage:      "Informe um texto",
	Rules: []validation.ValueRule[string]{
		{Name: "sourceCode", Message: "Use letras maiúsculas, hífen e números", Accept: sourceCode.MatchString},
	},
}

var revisionNoteRules = validation.FieldRules[string]{
	RequiredOnUpdate: "Informe o motivo da mudança de título",
	NotEmpty:         "Informe o motivo da mudança de título",
	Empty:            func(value string) bool { return value == "" },
	TypeRule:         "scalar",
	TypeMessage:      "Informe um texto",
}

var titleRule = validation.ForField("title", func(d articleValidationData) validation.Field[string] {
	return d.Title
}, articleTitle)

var importEntryValidator = validation.Validator[entity.ArticleImportEntry]{
	validation.ForField("title", func(entry entity.ArticleImportEntry) validation.Field[string] { return entry.Title }, articleTitle),
	validation.ForField("source_id", func(entry entity.ArticleImportEntry) validation.Field[string] { return entry.SourceID }, sourceCodeRules),
}

var articleValidators = validation.Validators[articleValidationData]{
	"create": {titleRule},
	"edit": {
		titleRule,
		validation.When(func(d articleValidationData, _ validation.Operation) bool {
			return d.Title.Present && !d.Title.Null && !d.Title.Invalid && d.Title.Value != d.previousTitle
		}, validation.ForField("revision_note", func(d articleValidationData) validation.Field[string] {
			return d.RevisionNote
		}, revisionNoteRules)),
	},
	"import": {
		validation.ForField("source", func(d articleValidationData) validation.Field[string] { return d.Source }, sourceCodeRules),
		validation.NestedMany("entries", func(d articleValidationData) validation.Field[[]validation.Field[entity.ArticleImportEntry]] {
			return d.Entries
		}, validation.FieldRules[[]validation.Field[entity.ArticleImportEntry]]{
			RequiredOnCreate: "Campo obrigatório",
			NotEmpty:         "Informe pelo menos um artigo",
			Empty:            func(entries []validation.Field[entity.ArticleImportEntry]) bool { return len(entries) == 0 },
			TypeRule:         "list",
			TypeMessage:      "Informe uma lista de artigos",
		}, validation.FieldRules[entity.ArticleImportEntry]{
			NotEmpty:    "Informe um artigo",
			TypeRule:    "object",
			TypeMessage: "Informe um objeto",
		}, importEntryValidator),
	},
}

func (t ArticlesTable) ValidateCreate(in entity.ArticleValidationInput) error {
	return articleValidators.Validate("create", articleValidationData{ArticleValidationInput: in}, validation.Create)
}

func (t ArticlesTable) ValidateEdit(article entity.Article, in entity.ArticleValidationInput) error {
	return articleValidators.Validate("edit", articleValidationData{ArticleValidationInput: in, previousTitle: article.Title}, validation.Update)
}

func (t ArticlesTable) ValidateImport(in entity.ArticleValidationInput) error {
	return articleValidators.Validate("import", articleValidationData{ArticleValidationInput: in}, validation.Create)
}
