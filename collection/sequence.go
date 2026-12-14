package collection

import (
	"fmt"
	"iter"
	"slices"
)

// Filter seleciona elementos sob demanda, propagando o primeiro erro.
func Filter[T any](source iter.Seq2[T,error], predicate func(T) bool) iter.Seq2[T,error] {
	return func(yield func(T,error) bool) {
		for item, err := range source {
			if err != nil {
				var zero T
				yield(zero,err)
				return
			}
			if predicate(item) && !yield(item,nil) {
				return
			}
		}
	}
}

func Reject[T any](source iter.Seq2[T,error], predicate func(T) bool) iter.Seq2[T,error] {
	return Filter(source,func(item T) bool { return !predicate(item) })
}

// Skip ignora os primeiros n elementos válidos; erros nunca são ignorados.
func Skip[T any](source iter.Seq2[T,error], n int) iter.Seq2[T,error] {
	return func(yield func(T,error) bool) {
		remaining := n
		for item,err := range source {
			if err != nil {
				var zero T
				yield(zero,err)
				return
			}
			if remaining > 0 {
				remaining--
				continue
			}
			if !yield(item,nil) { return }
		}
	}
}

// UniqueBy conserva a primeira ocorrência de cada chave.
func UniqueBy[T any,K comparable](source iter.Seq2[T,error], key func(T) K) iter.Seq2[T,error] {
	return func(yield func(T,error) bool) {
		seen := make(map[K]bool)
		for item,err := range source {
			if err != nil {
				var zero T
				yield(zero,err)
				return
			}
			k := key(item)
			if seen[k] { continue }
			seen[k] = true
			if !yield(item,nil) { return }
		}
	}
}

func Unique[T comparable](source iter.Seq2[T,error]) iter.Seq2[T,error] {
	return UniqueBy(source,func(item T) T { return item })
}

// Append percorre as origens em sequência, sem abrir a seguinte se o
// consumidor parar ou uma origem falhar.
func Append[T any](sources ...iter.Seq2[T,error]) iter.Seq2[T,error] {
	inputs := slices.Clone(sources)
	return func(yield func(T,error) bool) {
		for _,source := range inputs {
			for item,err := range source {
				if !yield(item,err) || err != nil { return }
			}
		}
	}
}

// FlatMap expande cada elemento em uma sequência tipada.
func FlatMap[T,U any](source iter.Seq2[T,error], expand func(T) iter.Seq2[U,error]) iter.Seq2[U,error] {
	return func(yield func(U,error) bool) {
		for item,err := range source {
			if err != nil {
				var zero U
				yield(zero,err)
				return
			}
			for child,err := range expand(item) {
				if !yield(child,err) || err != nil { return }
			}
		}
	}
}

// Chunk entrega blocos independentes de até size elementos. Em caso de
// erro, o bloco incompleto é descartado; size inválido não consome a origem.
func Chunk[T any](source iter.Seq2[T,error], size int) iter.Seq2[[]T,error] {
	return func(yield func([]T,error) bool) {
		if size <= 0 {
			yield(nil,fmt.Errorf("collection: tamanho do bloco deve ser positivo"))
			return
		}
		var chunk []T
		for item,err := range source {
			if err != nil { yield(nil,err); return }
			chunk = append(chunk,item)
			if len(chunk) == size {
				if !yield(chunk,nil) { return }
				chunk = nil
			}
		}
		if len(chunk)>0 { yield(chunk,nil) }
	}
}

// Window entrega janelas completas de tamanho size, deslocadas por step.
// Cada slice é independente. Não entrega a última janela incompleta.
func Window[T any](source iter.Seq2[T,error], size, step int) iter.Seq2[[]T,error] {
	return func(yield func([]T,error) bool) {
		if size <= 0 || step <= 0 {
			yield(nil,fmt.Errorf("collection: tamanho e passo devem ser positivos"))
			return
		}
		var buffer []T
		skip := 0
		for item,err := range source {
			if err != nil { yield(nil,err); return }
			if skip > 0 { skip--; continue }
			buffer = append(buffer,item)
			if len(buffer)==size {
				if !yield(slices.Clone(buffer),nil) { return }
				if step >= size {
					buffer = nil
					skip = step-size
				} else {
					copy(buffer,buffer[step:])
					clear(buffer[size-step:])
					buffer = buffer[:size-step]
				}
			}
		}
	}
}

// SortBy materializa por percurso, mantendo a ordem de entrada em empates.
// compare segue o contrato de slices.SortStableFunc.
func SortBy[T any](source iter.Seq2[T,error], compare func(T,T) int) iter.Seq2[T,error] {
	return func(yield func(T,error) bool) {
		items,err := Collect(source)
		if err != nil { var zero T; yield(zero,err); return }
		slices.SortStableFunc(items,compare)
		for _,item := range items {
			if !yield(item,nil) { return }
		}
	}
}

// Materialize lê uma única vez e devolve uma sequência reutilizável, mesmo
// quando a origem é um cursor de banco. Erros não publicam resultados parciais.
func Materialize[T any](source iter.Seq2[T,error]) (iter.Seq2[T,error],error) {
	items,err := Collect(source)
	if err != nil { return nil,err }
	return FromSlice(items),nil
}
