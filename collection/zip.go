package collection

import "iter"

// ZipWith combina duas sequências pela posição e termina quando uma delas
// acaba. Cada iterador aberto é encerrado mesmo quando o consumidor para.
// A origem da esquerda é lida primeiro em cada par; pode haver um elemento
// sem par consumido da esquerda quando a sequência da direita acaba.
func ZipWith[A, B, C any](left iter.Seq2[A, error], right iter.Seq2[B, error], combine func(A, B) (C, error)) iter.Seq2[C, error] {
	return func(yield func(C, error) bool) {
		next, stop := iter.Pull2(right)
		defer stop()
		for a, err := range left {
			var zero C
			if err != nil {
				yield(zero, err)
				return
			}
			b, err, ok := next()
			if !ok {
				return
			}
			if err != nil {
				yield(zero, err)
				return
			}
			result, err := combine(a, b)
			if !yield(result, err) || err != nil {
				return
			}
		}
	}
}

// Zip agrupa elementos do mesmo tipo em pares.
func Zip[T any](left, right iter.Seq2[T, error]) iter.Seq2[[2]T, error] {
	return ZipWith(left, right, func(a, b T) ([2]T, error) {
		return [2]T{a, b}, nil
	})
}
