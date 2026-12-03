package controller

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/web"
)

type MovimentosController struct {
	Pedidos table.PedidosTable
	Dialect orm.Dialect
}

type MovimentosPorCliente struct {
	Clientes []table.MovimentoCliente `json:"clientes"`
	Paging   orm.Paging               `json:"paging"`
}

func (c MovimentosController) Index(ctx context.Context, params url.Values) (MovimentosPorCliente, error) {
	filtro := table.FiltroMovimentos{Cliente: "%", Minimo: 1, Unidades: 1}
	for name, values := range params {
		field, _, _ := strings.Cut(name, "[")
		switch field {
		case "cliente", "unicos", "minimo", "unidades":
			if name != field || len(values) == 0 {
				return MovimentosPorCliente{}, movimentoInvalido()
			}
		default:
			continue
		}
		value := values[len(values)-1]
		switch field {
		case "cliente":
			filtro.Cliente = value
		case "unicos":
			if value != "0" && value != "1" {
				return MovimentosPorCliente{}, movimentoInvalido()
			}
			filtro.Unicos = value == "1"
		case "minimo", "unidades":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil || n < 1 || !relatorioInteiro.MatchString(value) {
				return MovimentosPorCliente{}, movimentoInvalido()
			}
			if field == "minimo" {
				filtro.Minimo = n
			} else {
				filtro.Unidades = n
			}
		}
	}
	req := (orm.PageSettings{Limit: 20, MaxLimit: 100}).Request(params)
	page, err := c.Pedidos.MovimentosPorCliente(ctx, c.Dialect, req, filtro)
	if errors.Is(err, orm.ErrPageOutOfBounds) {
		return MovimentosPorCliente{}, web.ErrNotFound
	}
	return MovimentosPorCliente{Clientes: page.Items, Paging: page.Paging}, err
}

func movimentoInvalido() error {
	errs := validation.Errors{}
	errs.Add("filtros", "formato", "Filtros de movimentos inválidos")
	return errs
}
