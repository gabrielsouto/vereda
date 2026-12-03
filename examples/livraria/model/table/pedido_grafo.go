package table

import (
	"context"

	"github.com/gabrielsouto/vereda/orm"
)

type PedidoGrafo struct {
	ID            int64       `json:"id"`
	FuncionarioID int64       `json:"funcionario_id"`
	Itens         []ItemGrafo `json:"itens"`
}

type ItemGrafo struct {
	ID         int64      `json:"-"`
	PedidoID   int64      `json:"-"`
	LivroID    int64      `json:"livro_id"`
	Quantidade int64      `json:"quantidade"`
	Notas      []NotaItem `json:"notas"`
}

type NotaItem struct {
	ItemID        int64  `json:"-"`
	FuncionarioID int64  `json:"funcionario_id"`
	Texto         string `json:"texto"`
}

type EdicaoPedidoGrafo struct {
	FuncionarioID *int64
	Itens         []ItemGrafo
}

type ProjecaoGrafo struct {
	Estrategia orm.AssociationStrategy
	Minimo     int64
	NotasDe    int64
}

func pedidosGrafo(db orm.Queryer) orm.Table[PedidoGrafo] {
	return orm.Table[PedidoGrafo]{DB: db, Projection: orm.Projection[PedidoGrafo]{
		Name: "pedido", Columns: []string{"id", "funcionario_id"},
		Targets: func(row *PedidoGrafo) []any { return []any{&row.ID, &row.FuncionarioID} },
	}}
}

func itensGrafo(db orm.Queryer) orm.Table[ItemGrafo] {
	return orm.Table[ItemGrafo]{DB: db, Projection: orm.Projection[ItemGrafo]{
		Name: "item_pedido", Columns: []string{"id", "pedido_id", "livro_id", "quantidade"},
		Targets: func(row *ItemGrafo) []any { return []any{&row.ID, &row.PedidoID, &row.LivroID, &row.Quantidade} },
	}}
}

func notasGrafo(db orm.Queryer) orm.Table[NotaItem] {
	return orm.Table[NotaItem]{DB: db, Projection: orm.Projection[NotaItem]{
		Name: "nota_item", Columns: []string{"item_id", "funcionario_id", "texto"},
		Targets: func(row *NotaItem) []any { return []any{&row.ItemID, &row.FuncionarioID, &row.Texto} },
	}}
}

func (t PedidosTable) LerGrafo(ctx context.Context, id int64, spec ProjecaoGrafo) (PedidoGrafo, error) {
	notas := orm.HasMany[ItemGrafo, NotaItem]{
		Target: notasGrafo(t.DB).Projection, ForeignKey: "item_id", Strategy: spec.Estrategia,
		ID: func(row *ItemGrafo) int64 { return row.ID }, OwnerID: func(row *NotaItem) int64 { return row.ItemID },
		Set: func(row *ItemGrafo, children []NotaItem) { row.Notas = children },
	}
	if spec.NotasDe != 0 {
		notas = notas.With(func(q orm.Query[NotaItem]) orm.Query[NotaItem] {
			return q.Where(orm.Condition{SQL: "{this}.funcionario_id = ?", Args: []any{spec.NotasDe}})
		})
	}
	itens := orm.HasMany[PedidoGrafo, ItemGrafo]{
		Target: itensGrafo(t.DB).Projection, ForeignKey: "pedido_id", Strategy: spec.Estrategia,
		ID: func(row *PedidoGrafo) int64 { return row.ID }, OwnerID: func(row *ItemGrafo) int64 { return row.PedidoID },
		Set:      func(row *PedidoGrafo, children []ItemGrafo) { row.Itens = children },
		Contains: []orm.Association[ItemGrafo]{notas},
	}
	if spec.Minimo != 0 {
		itens = itens.With(func(q orm.Query[ItemGrafo]) orm.Query[ItemGrafo] {
			return q.Where(orm.Condition{SQL: "{this}.quantidade >= ?", Args: []any{spec.Minimo}})
		})
	}
	return pedidosGrafo(t.DB).Find().Contain(itens).OneByKey(ctx, orm.Key{id})
}

func (t PedidosTable) EditarGrafo(ctx context.Context, dialect orm.Dialect, id int64, input EdicaoPedidoGrafo) (PedidoGrafo, error) {
	return orm.SaveGraph(ctx, t.DB, PedidoGrafo{ID: id}, orm.SavePlan[PedidoGrafo]{
		Save: func(ctx context.Context, tx orm.Queryer, row *PedidoGrafo) error {
			root, key := pedidosGrafo(tx), orm.Key{id}
			if err := root.LockByKey(ctx, "data", key); err != nil {
				return err
			}
			if _, err := root.Find().OneByKey(ctx, key); err != nil || input.FuncionarioID == nil {
				return err
			}
			_, err := root.UpdateByKey(ctx, key, orm.Column{Name: "funcionario_id", Value: *input.FuncionarioID})
			return err
		},
		Associations: []func(context.Context, orm.Queryer, *PedidoGrafo) error{
			func(ctx context.Context, tx orm.Queryer, row *PedidoGrafo) error {
				return salvarItensDoGrafo(ctx, tx, dialect, row.ID, input.Itens)
			},
		},
		AfterSave: func(ctx context.Context, tx orm.Queryer, row *PedidoGrafo) error {
			t.DB = tx
			var err error
			*row, err = t.LerGrafo(ctx, id, ProjecaoGrafo{})
			return err
		},
	})
}

func salvarItensDoGrafo(ctx context.Context, tx orm.Queryer, dialect orm.Dialect, id int64, itens []ItemGrafo) error {
	return orm.ReplaceCollection(ctx, tx, itens, orm.CollectionPlan[ItemGrafo, ItemGrafo, int64]{
		Current: func(ctx context.Context, tx orm.Queryer) ([]ItemGrafo, error) {
			return itensGrafo(tx).Find().Where(orm.Condition{SQL: "{this}.pedido_id = ?", Args: []any{id}}).OrderByID().All(ctx)
		},
		InputKey:   func(row ItemGrafo) int64 { return row.LivroID },
		CurrentKey: func(row ItemGrafo) int64 { return row.LivroID },
		Save: func(ctx context.Context, tx orm.Queryer, row ItemGrafo, previous *ItemGrafo) error {
			table := itensGrafo(tx)
			table.Dialect = dialect
			qty := orm.Column{Name: "quantidade", Value: row.Quantidade}
			var err error
			if previous == nil {
				row.ID, err = table.InsertID(ctx, orm.Column{Name: "pedido_id", Value: id}, orm.Column{Name: "livro_id", Value: row.LivroID}, qty)
			} else {
				row.ID = previous.ID
				_, err = table.UpdateByKey(ctx, orm.Key{row.ID}, qty)
			}
			if err != nil || row.Notas == nil {
				return err
			}
			return substituirNotas(ctx, tx, row.ID, row.Notas)
		},
		Delete: func(ctx context.Context, tx orm.Queryer, row ItemGrafo) error {
			return itensGrafo(tx).DeleteByID(ctx, row.ID)
		},
	})
}

func substituirNotas(ctx context.Context, tx orm.Queryer, item int64, notas []NotaItem) error {
	t := notasGrafo(tx)
	if _, err := t.DeleteAll(ctx, orm.Eq(orm.Col("item_id"), orm.Value(item))); err != nil {
		return err
	}
	rows := make([][]any, 0, len(notas))
	for _, nota := range notas {
		rows = append(rows, []any{item, nota.FuncionarioID, nota.Texto})
	}
	_, err := t.InsertMany(ctx, t.Columns, rows...)
	return err
}
