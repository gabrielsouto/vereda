package controller

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/web"
)

type PedidoGrafoController struct {
	Pedidos table.PedidosTable
	Dialect orm.Dialect
}

func (c PedidoGrafoController) View(r *http.Request) (table.PedidoGrafo, error) {
	id, err := grafoID(r.PathValue("id"))
	if err != nil {
		return table.PedidoGrafo{}, web.ErrNotFound
	}
	query := r.URL.Query()
	var options table.ProjecaoGrafo
	switch query.Get("estrategia") {
	case "", "select":
	case "subquery":
		options.Estrategia = orm.AssociationSubquery
	default:
		return table.PedidoGrafo{}, grafoInvalido()
	}
	if query.Has("minimo") {
		options.Minimo, err = grafoID(query.Get("minimo"))
		if err != nil {
			return table.PedidoGrafo{}, grafoInvalido()
		}
	}
	if query.Has("notas_de") {
		options.NotasDe, err = grafoID(query.Get("notas_de"))
		if err != nil {
			return table.PedidoGrafo{}, grafoInvalido()
		}
	}
	row, err := c.Pedidos.LerGrafo(r.Context(), id, options)
	return row, erroGrafo(err)
}

type pedidoGrafoInput struct {
	Funcionario validation.Field[int64]            `json:"funcionario_id"`
	Itens       validation.Field[[]itemGrafoInput] `json:"itens"`
}

type itemGrafoInput struct {
	LivroID    int64                              `json:"livro_id"`
	Quantidade int64                              `json:"quantidade"`
	Notas      validation.Field[[]table.NotaItem] `json:"notas"`
}

func (c PedidoGrafoController) Edit(w http.ResponseWriter, r *http.Request) {
	id, err := grafoID(r.PathValue("id"))
	if err != nil {
		web.ReplyJSON(w, 0, nil, web.ErrNotFound)
		return
	}
	web.JSONCommand(func(ctx context.Context, in pedidoGrafoInput) (table.PedidoGrafo, error) {
		edit, err := in.edicao()
		if err != nil {
			return table.PedidoGrafo{}, err
		}
		row, err := c.Pedidos.EditarGrafo(ctx, c.Dialect, id, edit)
		return row, erroGrafo(err)
	})(w, r)
}

func (in pedidoGrafoInput) edicao() (table.EdicaoPedidoGrafo, error) {
	var edit table.EdicaoPedidoGrafo
	if in.Funcionario.Present {
		if in.Funcionario.Invalid || in.Funcionario.Null || !idDoGrafo(in.Funcionario.Value) {
			return edit, grafoInvalido()
		}
		edit.FuncionarioID = &in.Funcionario.Value
	}
	if in.Itens.Null || in.Itens.Invalid || len(in.Itens.Value) > 100 {
		return edit, grafoInvalido()
	}
	if in.Itens.Present {
		edit.Itens = make([]table.ItemGrafo, 0, len(in.Itens.Value))
	}
	for _, item := range in.Itens.Value {
		if !idDoGrafo(item.LivroID) || !idDoGrafo(item.Quantidade) || item.Notas.Invalid || item.Notas.Null || len(item.Notas.Value) > 100 {
			return edit, grafoInvalido()
		}
		for _, nota := range item.Notas.Value {
			if !idDoGrafo(nota.FuncionarioID) || strings.TrimSpace(nota.Texto) == "" || len(nota.Texto) > 250 {
				return edit, grafoInvalido()
			}
		}
		edit.Itens = append(edit.Itens, table.ItemGrafo{LivroID: item.LivroID, Quantidade: item.Quantidade, Notas: item.Notas.Value})
	}
	return edit, nil
}

func grafoID(raw string) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n <= 0 {
		return 0, grafoInvalido()
	}
	return n, nil
}

func idDoGrafo(id int64) bool { return id > 0 && id <= 2147483647 }

func grafoInvalido() error {
	errs := validation.Errors{}
	errs.Add("pedido", "formato", "Dados do grafo inválidos")
	return errs
}

func erroGrafo(err error) error {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return web.ErrNotFound
	case errors.Is(err, orm.ErrDuplicateAssociationKey):
		return grafoInvalido()
	default:
		return err
	}
}
