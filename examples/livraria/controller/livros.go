package controller

import (
	"context"
	"errors"
	"net/url"
	"strconv"

	"github.com/gabrielsouto/vereda/examples/livraria/model/entity"
	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/web"
)

type LivrosController struct {
	Livros table.LivrosTable
}

type ListaLivros struct {
	Livros []entity.Livro `json:"livros"`
	Paging orm.Paging     `json:"paging"`
}

func (c LivrosController) Index(ctx context.Context, params url.Values) (ListaLivros, error) {
	q := c.Livros.Find().Contain(c.Livros.Editoras, c.Livros.Autores).OrderByID()
	// O filtro só é aplicado a IDs inteiros positivos.
	if editora, err := strconv.ParseInt(params.Get("editora_id"), 10, 32); err == nil && editora > 0 {
		q = q.Where(orm.Condition{SQL: "{this}.editora_id = ?", Args: []any{editora}})
	}
	req := (orm.PageSettings{Limit: 20, MaxLimit: 100}).Request(params)
	req.Sort = "" // ID é a ordem do contrato desta rota.
	page, err := q.Paginate(ctx, req)
	if errors.Is(err, orm.ErrPageOutOfBounds) {
		return ListaLivros{}, web.ErrNotFound
	}
	return ListaLivros{Livros: page.Items, Paging: page.Paging}, err
}
