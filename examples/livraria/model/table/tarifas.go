package table

import (
	"context"

	"github.com/gabrielsouto/vereda/orm"
)

type Tarifa struct {
	EditoraID  int64       `json:"editora_id"`
	VigenteEm  orm.Date    `json:"vigente_em"`
	Valor      orm.Decimal `json:"valor"`
	Ativa      bool        `json:"ativa"`
	Observacao *string     `json:"observacao"`
}

type MudancasTarifas struct {
	EditoraID    int64
	DesativarAte orm.Date
	ExcluirAte   orm.Date
	Inserir      []Tarifa
}

type ContagemTarifas struct {
	Atualizadas int64 `json:"atualizadas"`
	Excluidas   int64 `json:"excluidas"`
	Inseridas   int64 `json:"inseridas"`
}

type TarifasTable struct{ orm.Table[Tarifa] }

func NewTarifas(db orm.Queryer) TarifasTable {
	return TarifasTable{orm.Table[Tarifa]{
		DB: db, KeyColumns: []string{"editora_id", "vigente_em"},
		Projection: orm.Projection[Tarifa]{
			Name: "tarifa_editora", Columns: []string{"editora_id", "vigente_em", "valor", "ativa", "observacao"},
			Targets: func(row *Tarifa) []any {
				return []any{&row.EditoraID, &row.VigenteEm, &row.Valor, &row.Ativa, &row.Observacao}
			},
		},
	}}
}

// Aplicar executa as três operações na mesma transação. Uma colisão na
// inserção final também reverte as alterações e exclusões anteriores.
func (t TarifasTable) Aplicar(ctx context.Context, m MudancasTarifas) (ContagemTarifas, error) {
	var result ContagemTarifas
	err := orm.Transaction(ctx, t.DB, func(db orm.Queryer) error {
		t.DB = db
		editora := orm.Eq(orm.Col("editora_id"), orm.Value(m.EditoraID))
		date, ativa := orm.Col("vigente_em"), orm.Col("ativa")
		var err error
		result.Atualizadas, err = t.UpdateAll(ctx, orm.And(editora, orm.Lte(date, orm.Value(m.DesativarAte)), orm.Eq(ativa, orm.Value(true))),
			orm.Column{Name: "ativa", Value: false})
		if err != nil {
			return err
		}
		result.Excluidas, err = t.DeleteAll(ctx, orm.And(editora, orm.Lte(date, orm.Value(m.ExcluirAte)), orm.Eq(ativa, orm.Value(false))))
		if err != nil {
			return err
		}
		rows := make([][]any, 0, len(m.Inserir))
		for _, row := range m.Inserir {
			rows = append(rows, []any{m.EditoraID, row.VigenteEm, row.Valor, row.Ativa, row.Observacao})
		}
		result.Inseridas, err = t.InsertMany(ctx, t.Columns, rows...)
		return err
	})
	if err != nil {
		return ContagemTarifas{}, err
	}
	return result, nil
}
