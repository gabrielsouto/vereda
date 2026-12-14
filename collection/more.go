package collection

import (
	"fmt"
	"iter"
)

// StopWhen stops before the first matching element, without consuming later ones.
func StopWhen[T any](source iter.Seq2[T, error], stop func(T) bool) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for item, err := range source {
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			if stop(item) || !yield(item, nil) {
				return
			}
		}
	}
}

// TakeLast consumes the source once and keeps at most n elements in memory.
// Like Cake, it rejects nonpositive lengths without consuming the source.
func TakeLast[T any](source iter.Seq2[T, error], n int) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		if n <= 0 {
			yield(zero, fmt.Errorf("collection: tamanho deve ser positivo"))
			return
		}
		var ring []T
		next := 0
		for item, err := range source {
			if err != nil {
				yield(zero, err)
				return
			}
			if len(ring) < n {
				ring = append(ring, item)
			} else {
				ring[next] = item
				next = (next + 1) % n
			}
		}
		for i := range ring {
			if !yield(ring[(next+i)%len(ring)], nil) {
				return
			}
		}
	}
}

// FirstMatch returns the first matching element without scanning the rest.
func FirstMatch[T any](source iter.Seq2[T, error], predicate func(T) bool) (T, bool, error) {
	return First(Filter(source, predicate))
}

// Transpose returns columns of a rectangular matrix; ragged rows fail.
func Transpose[T any](source iter.Seq2[[]T, error]) ([][]T, error) {
	columns := make([][]T, 0)
	first := true
	for row, err := range source {
		if err != nil {
			return nil, err
		}
		if first {
			columns = make([][]T, len(row))
			first = false
		}
		if len(row) != len(columns) {
			return nil, fmt.Errorf("collection: matriz não retangular")
		}
		for i, value := range row {
			columns[i] = append(columns[i], value)
		}
	}
	return columns, nil
}
