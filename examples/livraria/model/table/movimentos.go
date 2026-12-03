package table

import (
	"context"

	"github.com/gabrielsouto/vereda/orm"
)

type FiltroMovimentos struct {
	Unicos   bool
	Cliente  string
	Minimo   int64
	Unidades int64
}

type MovimentoCliente struct {
	ClienteID          int64  `json:"cliente_id"`
	Movimentos         int64  `json:"movimentos"`
	UnidadesDevolvidas *int64 `json:"unidades_devolvidas"`
}

// MovimentosPorCliente combina pedidos e devoluções e devolve uma página de
// clientes. No modo único, cada pedido aparece uma vez no total de movimentos.
func (t PedidosTable) MovimentosPorCliente(ctx context.Context, dialect orm.Dialect, req orm.PageRequest, f FiltroMovimentos) (orm.Page[MovimentoCliente], error) {
	cliente, pedido := orm.Col("pedido.cliente_id"), orm.Col("pedido.id")
	quantidade := orm.Col("devolucao.quantidade")
	devolucoes := orm.Select[any](nil, "devolucao", nil, cliente.As("cliente_id"), pedido.As("pedido_id")).
		InnerJoin("pedido", orm.Eq(pedido, orm.Col("devolucao.pedido_id"))).
		Where(orm.Gte(quantidade, orm.Value(f.Unidades)))
	pedidos := orm.Select[any](nil, "pedido", nil, cliente.As("cliente_id"), pedido.As("pedido_id")).
		Where(orm.Gt(pedido, orm.Value(int64(0))))
	movimentos := pedidos.UnionAll(devolucoes)
	if f.Unicos {
		movimentos = pedidos.Union(devolucoes)
	}
	grupo := orm.Col("mov.cliente_id")
	validos := orm.Select[any](nil, "cliente", nil, orm.Col("cliente.id")).Where(
		orm.Eq(orm.Col("cliente.id"), grupo), orm.Like(orm.Col("cliente.nome"), orm.Value(f.Cliente)))
	unidades := orm.Select[any](nil, "devolucao", nil, orm.Sum(quantidade)).
		InnerJoin("pedido", orm.Eq(pedido, orm.Col("devolucao.pedido_id"))).
		Where(orm.Eq(cliente, grupo), orm.Gte(quantidade, orm.Value(f.Unidades)))
	total := orm.Count(orm.Col("mov.pedido_id"))
	q := orm.SelectFrom(t.DB, movimentos, "mov", func(row *MovimentoCliente) []any {
		return []any{&row.ClienteID, &row.Movimentos, &row.UnidadesDevolvidas}
	}, grupo.As("cliente_id"), total.As("movimentos"), orm.Scalar(unidades).As("unidades_devolvidas")).
		Where(orm.Exists(validos)).GroupBy(grupo).Having(orm.Gte(total, orm.Value(f.Minimo))).OrderBy(grupo, false)
	return q.Paginate(ctx, dialect, req)
}
