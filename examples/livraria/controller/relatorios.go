package controller

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/validation"
)

type RelatoriosController struct{ Editoras table.EditorasTable }

type LivrosPorEditora struct {
	Editoras []table.ResumoEditora `json:"editoras"`
}

type PrecosPorEditora struct {
	Editoras []table.PrecosEditora `json:"editoras"`
}

var relatorioInteiro = regexp.MustCompile(`^[0-9]{1,9}$`)

func (c RelatoriosController) PrecosPorEditora(ctx context.Context, params url.Values) (PrecosPorEditora, error) {
	var filtro table.FiltroPrecos
	for name := range params {
		field, _, _ := strings.Cut(name, "[")
		switch field {
		case "editoras", "titulo", "padrao", "teto":
			if name != field {
				return PrecosPorEditora{}, filtroPrecosInvalido()
			}
		}
	}
	get := func(field string) string {
		values := params[field]
		if len(values) == 0 {
			return ""
		}
		return values[len(values)-1]
	}
	filtro.Titulo, filtro.Padrao = get("titulo"), get("padrao")
	if params.Has("editoras") {
		filtro.Editoras = []int64{}
		if raw := get("editoras"); raw != "" {
			ids := strings.Split(raw, ",")
			if len(ids) > 100 {
				return PrecosPorEditora{}, filtroPrecosInvalido()
			}
			for _, token := range ids {
				id, err := strconv.ParseInt(token, 10, 64)
				if err != nil || id <= 0 || !relatorioInteiro.MatchString(token) {
					return PrecosPorEditora{}, filtroPrecosInvalido()
				}
				filtro.Editoras = append(filtro.Editoras, id)
			}
		}
	}
	if params.Has("teto") {
		raw := get("teto")
		teto, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || !relatorioInteiro.MatchString(raw) {
			return PrecosPorEditora{}, filtroPrecosInvalido()
		}
		filtro.Teto = &teto
	}
	editoras, err := c.Editoras.PrecosPorEditora(ctx, filtro)
	return PrecosPorEditora{Editoras: editoras}, err
}

func filtroPrecosInvalido() error {
	errs := validation.Errors{}
	errs.Add("filtros", "formato", "Filtros de preço inválidos")
	return errs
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
