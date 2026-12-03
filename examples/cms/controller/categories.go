package controller

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/web"
)

type CategoriesController struct{ Tree orm.Tree[string] }

type Category struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id"`
	Name     string `json:"name"`
}

type CategoryInput struct {
	Name     string                  `json:"name"`
	ParentID validation.Field[int64] `json:"parent_id"`
}

type CategoryMove struct {
	ID       int64                   `json:"id"`
	ParentID validation.Field[int64] `json:"parent_id"`
}

type MovedCategory struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id"`
}

func (c CategoriesController) Index(r *http.Request) ([]Category, error) {
	return categoryList(c.Tree.All(r.Context()))
}

func CategoryBranch(read func(context.Context, int64) ([]orm.TreeNode[string], error)) web.Action[[]Category] {
	return web.Param("id", func(ctx context.Context, key string) ([]Category, error) {
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || id < 1 {
			return nil, web.ErrNotFound
		}
		return categoryList(read(ctx, id))
	})
}

func categoryList(nodes []orm.TreeNode[string], err error) ([]Category, error) {
	if err != nil {
		return nil, categoryError(err)
	}
	list := make([]Category, 0, len(nodes))
	for _, node := range nodes {
		list = append(list, Category{ID: node.ID, ParentID: node.ParentID, Name: node.Data})
	}
	return list, nil
}

func (c CategoriesController) Add(ctx context.Context, in CategoryInput) (Category, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return Category{}, categoryValidation("name", "Informe um nome de até 100 caracteres")
	}
	parent, err := categoryParent(in.ParentID)
	if err != nil {
		return Category{}, err
	}
	id, err := c.Tree.Create(ctx, parent, orm.Column{Name: "name", Value: name})
	return Category{ID: id, ParentID: parent, Name: name}, categoryError(err)
}

func (c CategoriesController) Move(ctx context.Context, in CategoryMove) (MovedCategory, error) {
	if !in.ParentID.Present {
		return MovedCategory{}, categoryValidation("parent_id", "Informe o pai ou null")
	}
	parent, err := categoryParent(in.ParentID)
	if err != nil {
		return MovedCategory{}, err
	}
	err = c.Tree.Move(ctx, in.ID, parent)
	return MovedCategory{ID: in.ID, ParentID: parent}, categoryError(err)
}

func categoryParent(f validation.Field[int64]) (*int64, error) {
	if !f.Present || f.Null {
		return nil, nil
	}
	if f.Invalid || f.Value < 1 {
		return nil, categoryValidation("parent_id", "Informe um ID positivo ou null")
	}
	return &f.Value, nil
}

func categoryError(err error) error {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return web.ErrNotFound
	case errors.Is(err, orm.ErrTreeParent):
		return categoryValidation("parent_id", "Pai inexistente")
	case errors.Is(err, orm.ErrTreeCycle):
		return categoryValidation("parent_id", "A mudança criaria um ciclo")
	case errors.Is(err, orm.ErrTreeStructure):
		return web.ErrConflict
	default:
		return err
	}
}

type CategoryOrder struct {
	ID    int64 `json:"id"`
	Steps int   `json:"steps"`
}

type CategoryRemove struct {
	ID     int64 `json:"id"`
	Branch bool  `json:"branch"`
}

type CategoryChanged struct {
	ID int64 `json:"id"`
}

type TreeStatus struct {
	Valid bool `json:"valid"`
}

func (c CategoriesController) Reorder(ctx context.Context, in CategoryOrder) (CategoryChanged, error) {
	return CategoryChanged{ID: in.ID}, categoryError(c.Tree.Reorder(ctx, in.ID, in.Steps))
}

func (c CategoriesController) Remove(ctx context.Context, in CategoryRemove) (CategoryChanged, error) {
	remove := c.Tree.Remove
	if in.Branch {
		remove = c.Tree.DeleteBranch
	}
	return CategoryChanged{ID: in.ID}, categoryError(remove(ctx, in.ID))
}

func (c CategoriesController) Verify(r *http.Request) (TreeStatus, error) {
	valid, err := c.Tree.Verify(r.Context())
	return TreeStatus{Valid: valid}, categoryError(err)
}

func (c CategoriesController) Recover(ctx context.Context, _ struct{}) (TreeStatus, error) {
	err := c.Tree.Recover(ctx)
	return TreeStatus{Valid: err == nil}, categoryError(err)
}

func categoryValidation(field, message string) error {
	errs := validation.Errors{}
	errs.Add(field, "tree", message)
	return errs
}
