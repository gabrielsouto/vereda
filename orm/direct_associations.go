package orm

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

type AssociationStrategy uint8

const (
	// AssociationSelect carrega o destino em lotes de IDs das origens lidas.
	AssociationSelect AssociationStrategy = iota
	// AssociationSubquery usa o SELECT das chaves de origem como subconsulta.
	AssociationSubquery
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
	Strategy   AssociationStrategy
	// SourceKey deve corresponder à chave lida por ID. O padrão é id.
	SourceKey string
	finders   []Finder[R]
}

// With acrescenta finders para os destinos sem alterar a consulta das origens.
func (h HasMany[T, R]) With(finders ...Finder[R]) HasMany[T, R] {
	h.finders = append(slices.Clone(h.finders), finders...)
	return h
}

func (h HasMany[T, R]) containIn(q *Query[T]) { q.many = append(q.many, h) }

func (h HasMany[T, R]) load(ctx context.Context, db Queryer, items []T, source parentSelection, style identifierStyle) error {
	query := (Table[R]{DB: db, Dialect:style.dialect,quoted:style.enabled, Projection: h.Target}).Find().Contain(h.Contains...).OrderByID().With(h.finders...)
	var condition Condition
	switch h.Strategy {
	case AssociationSelect:
	case AssociationSubquery:
		if len(items) == 0 {
			return nil
		}
		key := h.SourceKey
		if key == "" {
			key = "id"
		}
		statement, args, err := source(key)
		if err != nil {
			return err
		}
		condition = Condition{SQL: "{this}." + style.name(h.ForeignKey) + " IN (" + statement + ")", Args: args}
	default:
		return fmt.Errorf("orm: estratégia de associação inválida %d", h.Strategy)
	}
	return loadDirect(ctx, items, query, h.ForeignKey,
		func(t *T) (int64, bool) { return h.ID(t), true }, h.OwnerID, h.Set, condition)
}

// HasOne carrega o destino com chave estrangeira única. Se ela não estiver
// presente no conjunto, Set recebe nil.
type HasOne[T, R any] struct {
	Target     Projection[R]
	ForeignKey string
	ID         func(*T) int64
	OwnerID    func(*R) int64
	Set        func(*T, *R)
	Contains []Association[R]
	finders []Finder[R]
}

func (h HasOne[T,R]) With(finders ...Finder[R]) HasOne[T,R] {h.finders=append(slices.Clone(h.finders),finders...);return h}

func (h HasOne[T, R]) containIn(q *Query[T]) { q.many = append(q.many, h) }

func (h HasOne[T, R]) load(ctx context.Context, db Queryer, items []T, _ parentSelection, style identifierStyle) error {
	query := (Table[R]{DB: db, Dialect:style.dialect,quoted:style.enabled, Projection: h.Target}).Find().Contain(h.Contains...).OrderByID().With(h.finders...)
	return loadDirect(ctx, items, query, h.ForeignKey,
		func(t *T) (int64, bool) { return h.ID(t), true }, h.OwnerID,
		func(t *T, related []R) { h.Set(t, firstRelated(related)) }, Condition{})
}

// OptionalBelongsTo carrega os destinos de chaves estrangeiras anuláveis em lote.
// A projeção do destino pode usar a mesma tabela da entidade de origem.
type OptionalBelongsTo[T, R any] struct {
	Target    Projection[R]
	ForeignID func(*T) (int64, bool)
	ID        func(*R) int64
	Set       func(*T, *R)
	BindingKey string
	Contains []Association[R]
	finders []Finder[R]
}

func (b OptionalBelongsTo[T,R]) With(finders ...Finder[R]) OptionalBelongsTo[T,R] {b.finders=append(slices.Clone(b.finders),finders...);return b}

func (b OptionalBelongsTo[T, R]) containIn(q *Query[T]) { q.many = append(q.many, b) }

func (b OptionalBelongsTo[T, R]) load(ctx context.Context, db Queryer, items []T, _ parentSelection, style identifierStyle) error {
	query := (Table[R]{DB: db, Dialect:style.dialect,quoted:style.enabled, Projection: b.Target}).Find().Contain(b.Contains...).OrderByID().With(b.finders...)
	binding:=b.BindingKey
	if binding==""{binding="id"}
	return loadDirect(ctx, items, query, binding, b.ForeignID, b.ID,
		func(t *T, related []R) { b.Set(t, firstRelated(related)) }, Condition{})
}

func firstRelated[R any](related []R) *R {
	if len(related) == 0 {
		return nil
	}
	return &related[0]
}

func loadDirect[T, R any](ctx context.Context, items []T, query Query[R], column string,
	key func(*T) (int64, bool), match func(*R) int64, set func(*T, []R), source Condition,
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
	load := func(filter Condition) error {
		related, err := query.Where(filter).All(ctx)
		if err != nil {
			return err
		}
		for _, item := range related {
			id := match(&item)
			if seen[id] {
				groups[id] = append(groups[id], item)
			}
		}
		return nil
	}
	if source.SQL != "" {
		if err := load(source); err != nil {
			return err
		}
	} else {
		// Mantém cada lote abaixo do limite portátil do SQLite e SQL Server.
		batchSize := 999-len(query.args)
		if batchSize < 1 {
			return fmt.Errorf("orm: filtro de associação excede o limite de parâmetros")
		}
		for offset := 0; offset < len(ids); offset += batchSize {
			batch := ids[offset:min(offset+batchSize, len(ids))]
			marks := strings.TrimSuffix(strings.Repeat("?, ", len(batch)), ", ")
			if err := load(Condition{SQL: "{this}." + query.table.style().name(column) + " IN (" + marks + ")", Args: batch}); err != nil {
				return err
			}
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
