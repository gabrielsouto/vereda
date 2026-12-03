package controller

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/validation"
)

type RelatoriosController struct{ Editoras table.EditorasTable }

type LivrosPorEditora struct {
	Editoras []table.ResumoEditora `json:"editoras"`
}

var quatroDigitos = regexp.MustCompile(`^[0-9]{4}$`)

func (c RelatoriosController) LivrosPorEditora(ctx context.Context, params url.Values) (LivrosPorEditora, error) {
	var ano string
	for name := range params {
		if strings.HasPrefix(name, "ano[") {
			return LivrosPorEditora{}, anoInvalido()
		}
	}
	if values := params["ano"]; len(values) > 0 {
		ano = values[len(values)-1]
		if !quatroDigitos.MatchString(ano) || ano == "0000" {
			return LivrosPorEditora{}, anoInvalido()
		}
	}
	editoras, err := c.Editoras.LivrosPorEditora(ctx, ano)
	return LivrosPorEditora{Editoras: editoras}, err
}

func anoInvalido() error {
	errs := validation.Errors{}
	errs.Add("ano", "formato", "Informe um ano de quatro dígitos")
	return errs
}
