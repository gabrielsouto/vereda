package orm

import (
	"context"
	"fmt"
	"strings"
)

// HasMany carrega as linhas que apontam para cada entidade pela ForeignKey.
// Contains permite pedir relações dos filhos, como contain('Itens.Livros') no Cake.
type HasMany[T, R any] struct {
	Target     Projection[R]
	ForeignKey string
	ID         func(*T) int64
	OwnerID    func(*R) int64
	Set        func(*T, []R)
	Contains   []Association[R]
}

func (h HasMany[T, R]) containIn(q *Query[T]) { q.many = append(q.many, h) }

func (h HasMany[T, R]) load(ctx context.Context, db Queryer, items []T) error {
	return loadDirect(ctx, db, items, h.Target, h.ForeignKey,
		func(t *T) (int64, bool) { return h.ID(t), true }, h.OwnerID, h.Set, h.Contains)
}

// HasOne carrega o destino com chave estrangeira única. Se ela não estiver
// presente no conjunto, Set recebe nil.
type HasOne[T, R any] struct {
	Target     Projection[R]
	ForeignKey string
	ID         func(*T) int64
	OwnerID    func(*R) int64
	Set        func(*T, *R)
}

func (h HasOne[T, R]) containIn(q *Query[T]) { q.many = append(q.many, h) }

func (h HasOne[T, R]) load(ctx context.Context, db Queryer, items []T) error {
	return loadDirect(ctx, db, items, h.Target, h.ForeignKey,
		func(t *T) (int64, bool) { return h.ID(t), true }, h.OwnerID,
		func(t *T, related []R) { h.Set(t, firstRelated(related)) }, nil)
}

// OptionalBelongsTo carrega os destinos de chaves estrangeiras anuláveis em lote.
// A projeção do destino pode usar a mesma tabela da entidade de origem.
type OptionalBelongsTo[T, R any] struct {
	Target    Projection[R]
	ForeignID func(*T) (int64, bool)
	ID        func(*R) int64
	Set       func(*T, *R)
}

func (b OptionalBelongsTo[T, R]) containIn(q *Query[T]) { q.many = append(q.many, b) }

func (b OptionalBelongsTo[T, R]) load(ctx context.Context, db Queryer, items []T) error {
	return loadDirect(ctx, db, items, b.Target, "id", b.ForeignID, b.ID,
		func(t *T, related []R) { b.Set(t, firstRelated(related)) }, nil)
}

func firstRelated[R any](related []R) *R {
	if len(related) == 0 {
		return nil
	}
	return &related[0]
}

func loadDirect[T, R any](ctx context.Context, db Queryer, items []T, target Projection[R], column string,
	key func(*T) (int64, bool), match func(*R) int64, set func(*T, []R), contains []Association[R],
) error {
	if !identifier.MatchString(column) {
		return fmt.Errorf("orm: coluna inválida %q", column)
	}
	var ids []any
	seen := make(map[int64]bool, len(items))
	for i := range items {
		if id, ok := key(&items[i]); ok && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	groups := make(map[int64][]R, len(ids))
	// Mantém cada lote abaixo do limite de parâmetros do SQL Server.
	for offset := 0; offset < len(ids); offset += 1000 {
		batch := ids[offset:min(offset+1000, len(ids))]
		marks := strings.TrimSuffix(strings.Repeat("?, ", len(batch)), ", ")
		query := (Table[R]{DB: db, Projection: target}).Find().Contain(contains...).OrderByID()
		related, err := query.Where(Condition{SQL: "{this}." + column + " IN (" + marks + ")", Args: batch}).All(ctx)
		if err != nil {
			return err
		}
		for _, item := range related {
			id := match(&item)
			groups[id] = append(groups[id], item)
		}
	}
	for i := range items {
		list := []R{}
		if id, ok := key(&items[i]); ok && len(groups[id]) != 0 {
			list = groups[id]
		}
		set(&items[i], list)
	}
	return nil
}
