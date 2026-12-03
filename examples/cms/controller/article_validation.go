package controller

import (
	"context"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
)

type ArticleValidationResult struct {
	Scenario string `json:"scenario"`
	Valid    bool   `json:"valid"`
}

func (c ArticlesController) ValidateCreate(_ context.Context, input entity.ArticleValidationInput) (ArticleValidationResult, error) {
	err := c.Articles.ValidateCreate(input)
	return ArticleValidationResult{Scenario: "create", Valid: err == nil}, err
}

func (c ArticlesController) ValidateEdit(ctx context.Context, slug string, input entity.ArticleValidationInput) (ArticleValidationResult, error) {
	article, err := c.owned(ctx, slug)
	if err != nil {
		return ArticleValidationResult{}, err
	}
	err = c.Articles.ValidateEdit(article, input)
	return ArticleValidationResult{Scenario: "edit", Valid: err == nil}, err
}

func (c ArticlesController) ValidateImport(_ context.Context, input entity.ArticleValidationInput) (ArticleValidationResult, error) {
	err := c.Articles.ValidateImport(input)
	return ArticleValidationResult{Scenario: "import", Valid: err == nil}, err
}
