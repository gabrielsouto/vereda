package orm

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Key contém os valores da chave na ordem de Table.KeyColumns.
type Key []any

func (t Table[T]) keyColumns(key Key) ([]string, error) {
	columns := t.KeyColumns
	if len(columns) == 0 {
		columns = []string{"id"}
	}
	if len(key) != len(columns) {
		return nil, fmt.Errorf("orm: chave de %s exige %d valores", t.Name, len(columns))
	}
	if err := validateColumnNames(columns); err != nil {
		return nil, err
	}
	for _, value := range key {
		if value == nil {
			return nil, fmt.Errorf("orm: componente nulo na chave de %s", t.Name)
		}
	}
	return columns, nil
}

// OneByKey busca a chave completa, mantendo os finders e as associações do SELECT.
func (q Query[T]) OneByKey(ctx context.Context, key Key) (T, error) {
	var item T
	columns, err := q.table.keyColumns(key)
	if err != nil {
		return item, err
	}
	terms := make([]string, len(columns))
	for i, col := range columns {
		terms[i] = "{this}." + q.table.style().name(col) + " = ?"
	}
	q = q.Where(Condition{SQL: strings.Join(terms, " AND "), Args: key})
	items, err := q.All(ctx)
	if err != nil {
		return item, err
	}
	if len(items) == 0 {
		return item, sql.ErrNoRows
	}
	return items[0], nil
}

// UpdateByKey grava os campos na linha identificada pela chave completa.
func (t Table[T]) UpdateByKey(ctx context.Context, key Key, columns ...Column) (int64, error) {
	condition, err := t.keyPredicate(key)
	if err != nil {
		return 0, err
	}
	if t.Timestamp != nil && len(columns) > 0 {
		columns, err = t.Timestamp.Apply(TimestampUpdate, columns...)
		if err != nil {
			return 0, err
		}
	}
	return t.UpdateAll(ctx, condition, columns...)
}

// DeleteByKey apaga a linha identificada pela chave completa.
func (t Table[T]) DeleteByKey(ctx context.Context, key Key) (int64, error) {
	condition, err := t.keyPredicate(key)
	if err != nil {
		return 0, err
	}
	return t.DeleteAll(ctx, condition)
}

func (t Table[T]) keyPredicate(key Key) (Predicate, error) {
	columns, err := t.keyColumns(key)
	if err != nil {
		return Predicate{}, err
	}
	terms := make([]Predicate, len(columns))
	for i, col := range columns {
		terms[i] = Eq(Col(col), Value(key[i]))
	}
	return And(terms...), nil
}
