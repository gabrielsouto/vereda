package table

import (
	"strings"

	"github.com/gabrielsouto/vereda/examples/livraria/model/entity"
	"github.com/gabrielsouto/vereda/orm"
)

type FuncionariosTable struct {
	orm.Table[entity.Funcionario]
	Gerentes     orm.OptionalBelongsTo[entity.Funcionario, entity.Pessoa]
	Habilitacoes orm.HasOne[entity.Funcionario, entity.Habilitacao]
}

func NewFuncionarios(db orm.Queryer) FuncionariosTable {
	return FuncionariosTable{
		Table: orm.Table[entity.Funcionario]{
			DB: db,
			Projection: orm.Projection[entity.Funcionario]{
				Name: "funcionario", Columns: []string{"id", "nome", "gerente_id"},
				Targets: func(f *entity.Funcionario) []any { return []any{&f.ID, &f.Nome, &f.GerenteID} },
			},
		},
		Gerentes: orm.OptionalBelongsTo[entity.Funcionario, entity.Pessoa]{
			Target: orm.Projection[entity.Pessoa]{
				Name: "funcionario", Columns: []string{"id", "nome"},
				Targets: func(g *entity.Pessoa) []any { return []any{&g.ID, &g.Nome} },
			},
			ForeignID: func(f *entity.Funcionario) (int64, bool) {
				if f.GerenteID == nil {
					return 0, false
				}
				return *f.GerenteID, true
			},
			ID:  func(g *entity.Pessoa) int64 { return g.ID },
			Set: func(f *entity.Funcionario, g *entity.Pessoa) { f.Gerente = g },
		},
		Habilitacoes: orm.HasOne[entity.Funcionario, entity.Habilitacao]{
			Target: orm.Projection[entity.Habilitacao]{
				Name: "habilitacao", Columns: []string{"id", "numero", "categoria", "funcionario_id"},
				Targets: func(h *entity.Habilitacao) []any { return []any{&h.ID, &h.Numero, &h.Categoria, &h.FuncionarioID} },
			},
			ForeignKey: "funcionario_id",
			ID:         func(f *entity.Funcionario) int64 { return f.ID },
			OwnerID:    func(h *entity.Habilitacao) int64 { return h.FuncionarioID },
			Set: func(f *entity.Funcionario, h *entity.Habilitacao) {
				if h != nil {
					// SQL Server devolve CHAR preenchido com espaços.
					h.Categoria = strings.TrimRight(h.Categoria, " ")
				}
				f.Habilitacao = h
			},
		},
	}
}
