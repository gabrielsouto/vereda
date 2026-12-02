package controller

import (
	"context"
	"net/url"

	"github.com/gabrielsouto/vereda/examples/livraria/model/entity"
	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
)

type FuncionariosController struct{ Funcionarios table.FuncionariosTable }

func (c FuncionariosController) Index(ctx context.Context, _ url.Values) ([]entity.Funcionario, error) {
	t := c.Funcionarios
	return t.Find().Contain(t.Gerentes, t.Habilitacoes).OrderByID().All(ctx)
}
