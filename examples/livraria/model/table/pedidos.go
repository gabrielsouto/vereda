package table

import (
	"github.com/gabrielsouto/vereda/examples/livraria/model/entity"
	"github.com/gabrielsouto/vereda/orm"
)

type PedidosTable struct {
	orm.Table[entity.Pedido]
	Clientes     orm.BelongsTo[entity.Pedido]
	Funcionarios orm.BelongsTo[entity.Pedido]
	Itens        orm.HasMany[entity.Pedido, entity.ItemPedido]
}

func NewPedidos(db orm.Queryer) PedidosTable {
	livro := orm.BelongsTo[entity.ItemPedido]{
		ForeignKey: "livro_id",
		Projection: orm.Projection[entity.ItemPedido]{
			Name: "livro", Columns: []string{"id", "titulo"},
			Targets: func(i *entity.ItemPedido) []any { return []any{&i.Livro.ID, &i.Livro.Titulo} },
		},
	}
	return PedidosTable{
		Table: orm.Table[entity.Pedido]{
			DB: db,
			Projection: orm.Projection[entity.Pedido]{
				Name: "pedido", Columns: []string{"id", "cliente_id", "funcionario_id"},
				Targets: func(p *entity.Pedido) []any { return []any{&p.ID, &p.ClienteID, &p.FuncionarioID} },
			},
		},
		Clientes: orm.BelongsTo[entity.Pedido]{
			ForeignKey: "cliente_id",
			Projection: orm.Projection[entity.Pedido]{
				Name: "cliente", Columns: []string{"id", "nome"},
				Targets: func(p *entity.Pedido) []any { return []any{&p.Cliente.ID, &p.Cliente.Nome} },
			},
		},
		Funcionarios: orm.BelongsTo[entity.Pedido]{
			ForeignKey: "funcionario_id",
			Projection: orm.Projection[entity.Pedido]{
				Name: "funcionario", Columns: []string{"id", "nome"},
				Targets: func(p *entity.Pedido) []any { return []any{&p.Funcionario.ID, &p.Funcionario.Nome} },
			},
		},
		Itens: orm.HasMany[entity.Pedido, entity.ItemPedido]{
			Target: orm.Projection[entity.ItemPedido]{
				Name: "item_pedido", Columns: []string{"id", "pedido_id", "livro_id", "quantidade"},
				Targets: func(i *entity.ItemPedido) []any { return []any{&i.ID, &i.PedidoID, &i.LivroID, &i.Quantidade} },
			},
			ForeignKey: "pedido_id",
			ID:         func(p *entity.Pedido) int64 { return p.ID },
			OwnerID:    func(i *entity.ItemPedido) int64 { return i.PedidoID },
			Set:        func(p *entity.Pedido, itens []entity.ItemPedido) { p.Itens = itens },
			Contains:   []orm.Association[entity.ItemPedido]{livro},
		},
	}
}
