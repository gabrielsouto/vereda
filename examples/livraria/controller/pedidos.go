package controller

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/gabrielsouto/vereda/examples/livraria/model/entity"
	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/web"
)

type PedidosController struct{ Pedidos table.PedidosTable }

func (c PedidosController) View(ctx context.Context, rawID string) (entity.Pedido, error) {
	id, err := strconv.ParseInt(rawID, 10, 32)
	if err != nil || id <= 0 {
		return entity.Pedido{}, web.ErrNotFound
	}
	t := c.Pedidos
	pedido, err := t.Find().Contain(t.Clientes, t.Funcionarios, t.Itens).OneBy(ctx, "id", id)
	if errors.Is(err, sql.ErrNoRows) {
		return pedido, web.ErrNotFound
	}
	return pedido, err
}
