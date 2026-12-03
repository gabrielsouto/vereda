// Package collection transforma sequências tipadas que podem falhar durante a leitura.
package collection

import "iter"

// FromSlice percorre os elementos na ordem da slice.
func FromSlice[T any](items []T) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for _, item := range items {
			if !yield(item, nil) {
				return
			}
		}
	}
}

// Map aplica transform a cada elemento consumido e encerra no primeiro erro.
func Map[T, U any](source iter.Seq2[T, error], transform func(T) (U, error)) iter.Seq2[U, error] {
	return func(yield func(U, error) bool) {
		for item, err := range source {
			var result U
			if err == nil {
				result, err = transform(item)
			}
			if !yield(result, err) || err != nil {
				return
			}
		}
	}
}

// Take entrega até n elementos. Para n <= 0, a origem fica intacta.
func Take[T any](source iter.Seq2[T, error], n int) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		remaining := n
		if remaining <= 0 {
			return
		}
		for item, err := range source {
			remaining--
			if !yield(item, err) || err != nil || remaining == 0 {
				return
			}
		}
	}
}

// Collect materializa a sequência em uma slice.
func Collect[T any](source iter.Seq2[T, error]) ([]T, error) {
	return Reduce(source, make([]T, 0), func(items []T, item T) []T {
		return append(items, item)
	})
}

// Reduce acumula os elementos em ordem e devolve o valor zero em caso de erro.
func Reduce[T, U any](source iter.Seq2[T, error], initial U, fold func(U, T) U) (U, error) {
	result := initial
	for item, err := range source {
		if err != nil {
			var zero U
			return zero, err
		}
		result = fold(result, item)
	}
	return result, nil
}

// GroupBy mantém a ordem dos elementos dentro de cada grupo.
func GroupBy[T any, K comparable](source iter.Seq2[T, error], key func(T) K) (map[K][]T, error) {
	return Reduce(source, make(map[K][]T), func(result map[K][]T, item T) map[K][]T {
		k := key(item)
		result[k] = append(result[k], item)
		return result
	})
}

// IndexBy indexa os elementos pela chave. Em colisões, prevalece o último.
func IndexBy[T any, K comparable](source iter.Seq2[T, error], key func(T) K) (map[K]T, error) {
	return Combine(source, key, func(item T) T { return item })
}

// Combine projeta chaves e valores. Em colisões, prevalece o último.
func Combine[T any, K comparable, V any](source iter.Seq2[T, error], key func(T) K, value func(T) V) (map[K]V, error) {
	return Reduce(source, make(map[K]V), func(result map[K]V, item T) map[K]V {
		result[key(item)] = value(item)
		return result
	})
}
