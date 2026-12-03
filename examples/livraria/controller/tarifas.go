package controller

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/web"
)

type TarifasController struct{ Tarifas table.TarifasTable }

func (c TarifasController) View(r *http.Request) (table.Tarifa, error) {
	key, err := tarifaKey(r)
	if err != nil {
		return table.Tarifa{}, err
	}
	return c.buscar(r.Context(), key)
}

func (c TarifasController) Edit(w http.ResponseWriter, r *http.Request) {
	key, err := tarifaKey(r)
	if err != nil {
		web.ReplyJSON(w, 0, nil, err)
		return
	}
	web.JSONCommand(func(ctx context.Context, in struct {
		Observacao *string `json:"observacao"`
	}) (table.Tarifa, error) {
		if !observacaoValida(in.Observacao) {
			return table.Tarifa{}, tarifaInvalida()
		}
		_, err := c.Tarifas.UpdateByKey(ctx, key, orm.Column{Name: "observacao", Value: in.Observacao})
		if err != nil {
			return table.Tarifa{}, err
		}
		return c.buscar(ctx, key)
	})(w, r)
}

type NovaTarifa struct {
	VigenteEm  string  `json:"vigente_em"`
	Valor      string  `json:"valor"`
	Ativa      *bool   `json:"ativa"`
	Observacao *string `json:"observacao"`
}

type LoteTarifas struct {
	EditoraID    int64        `json:"editora_id"`
	DesativarAte string       `json:"desativar_ate"`
	ExcluirAte   string       `json:"excluir_ate"`
	Inserir      []NovaTarifa `json:"inserir"`
}

func (c TarifasController) Lote(ctx context.Context, in LoteTarifas) (table.ContagemTarifas, error) {
	deactivate, err1 := orm.ParseDate(in.DesativarAte)
	remove, err2 := orm.ParseDate(in.ExcluirAte)
	if err1 != nil || err2 != nil || in.EditoraID <= 0 || in.EditoraID > 2147483647 || len(in.Inserir) > 100 {
		return table.ContagemTarifas{}, tarifaInvalida()
	}
	mudancas := table.MudancasTarifas{EditoraID: in.EditoraID, DesativarAte: deactivate, ExcluirAte: remove}
	for _, row := range in.Inserir {
		date, err1 := orm.ParseDate(row.VigenteEm)
		value, err2 := orm.ParseDecimal(row.Valor, 18, 4)
		if err1 != nil || err2 != nil || row.Ativa == nil || !observacaoValida(row.Observacao) {
			return table.ContagemTarifas{}, tarifaInvalida()
		}
		mudancas.Inserir = append(mudancas.Inserir, table.Tarifa{VigenteEm: date, Valor: value, Ativa: *row.Ativa, Observacao: row.Observacao})
	}
	return c.Tarifas.Aplicar(ctx, mudancas)
}

func tarifaKey(r *http.Request) (orm.Key, error) {
	id, idErr := strconv.ParseInt(r.PathValue("editora"), 10, 32)
	date, dateErr := orm.ParseDate(r.PathValue("data"))
	if idErr != nil || id <= 0 || dateErr != nil {
		return nil, web.ErrNotFound
	}
	return orm.Key{id, date}, nil
}

func (c TarifasController) buscar(ctx context.Context, key orm.Key) (table.Tarifa, error) {
	row, err := c.Tarifas.Find().OneByKey(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		err = web.ErrNotFound
	}
	return row, err
}

func observacaoValida(text *string) bool { return text == nil || len(*text) <= 500 }

func tarifaInvalida() error {
	errs := validation.Errors{}
	errs.Add("tarifas", "formato", "Dados de tarifa inválidos")
	return errs
}
