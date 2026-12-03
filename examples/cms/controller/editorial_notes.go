package controller

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/web"
)

type EditorialNotesController struct{ Notes table.EditorialNotesTable }

type EditorialInput struct {
	ID       int64  `json:"id"`
	OwnerID  int64  `json:"owner_id"`
	Subject  string `json:"subject"`
	State    string `json:"state"`
	Priority bool   `json:"priority"`
}

type EditorialID struct {
	ID int64 `json:"id"`
}

func (c EditorialNotesController) View(ctx context.Context, raw string) (entity.EditorialNote, error) {
	id, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || id < 1 {
		return entity.EditorialNote{}, web.ErrNotFound
	}
	user, _ := web.Identity[entity.User](ctx)
	note, err := c.Notes.GetOwned(ctx, id, user.ID)
	return note, editorialError(err)
}

func (c EditorialNotesController) Add(ctx context.Context, in EditorialInput) (entity.EditorialNote, error) {
	if err := in.validate(); err != nil {
		return entity.EditorialNote{}, err
	}
	user, _ := web.Identity[entity.User](ctx)
	return c.Notes.Create(ctx, entity.EditorialNote{UserID: user.ID, Subject: in.Subject, State: in.State, Priority: in.Priority})
}

func (c EditorialNotesController) Edit(ctx context.Context, in EditorialInput) (entity.EditorialNote, error) {
	if err := in.validate(); err != nil {
		return entity.EditorialNote{}, err
	}
	user, _ := web.Identity[entity.User](ctx)
	note, err := c.Notes.Edit(ctx, entity.EditorialNote{ID: in.ID, UserID: in.OwnerID, Subject: in.Subject, State: in.State, Priority: in.Priority}, user.ID)
	return note, editorialError(err)
}

func (c EditorialNotesController) Touch(ctx context.Context, in EditorialID) (entity.EditorialNote, error) {
	user, _ := web.Identity[entity.User](ctx)
	note, err := c.Notes.Review(ctx, in.ID, user.ID)
	return note, editorialError(err)
}

func (c EditorialNotesController) Delete(ctx context.Context, in EditorialID) (EditorialID, error) {
	user, _ := web.Identity[entity.User](ctx)
	return in, editorialError(c.Notes.Remove(ctx, in.ID, user.ID))
}

func (in *EditorialInput) validate() error {
	in.Subject = strings.TrimSpace(in.Subject)
	if len(in.Subject) != 0 && len(in.Subject) <= 160 && (in.State == "open" || in.State == "closed") && in.OwnerID >= 0 && in.OwnerID <= 2147483647 {
		return nil
	}
	errs := validation.Errors{}
	errs.Add("note", "format", "Dados da nota editorial inválidos")
	return errs
}

func editorialError(err error) error {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return web.ErrNotFound
	case errors.Is(err, table.ErrEditorialOwner):
		return web.ErrForbidden
	default:
		return err
	}
}
