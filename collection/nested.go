package collection

import (
	"fmt"
	"iter"
)

// Node holds a typed value and its descendants, without modifying the input.
type Node[T any] struct {
	Value T
	Children []Node[T]
}

// Nest builds a forest from an adjacency list, preserving sibling order.
// A missing parent is treated as a root, as in Cake Collection::nest.
// Duplicate keys and cycles are rejected instead of silently losing data.
func Nest[T any, K comparable](source iter.Seq2[T, error], key func(T) K, parent func(T) (K, bool)) ([]Node[T], error) {
	items, err := Collect(source)
	if err != nil {
		return nil, err
	}
	index := make(map[K]int, len(items))
	for i, item := range items {
		k := key(item)
		if _, exists := index[k]; exists {
			return nil, fmt.Errorf("collection: chave duplicada em Nest")
		}
		index[k] = i
	}
	children := make([][]int, len(items))
	var roots []int
	for i, item := range items {
		p, present := parent(item)
		j, exists := index[p]
		if !present || !exists {
			roots = append(roots, i)
		} else {
			children[j] = append(children[j], i)
		}
	}
	// Every node has at most one parent. A traversal from roots reaches
	// all nodes exactly when the adjacency list is acyclic.
	visited := 0
	var build func(int) Node[T]
	build = func(i int) Node[T] {
		visited++
		node := Node[T]{Value: items[i], Children: make([]Node[T], 0, len(children[i]))}
		for _, child := range children[i] {
			node.Children = append(node.Children, build(child))
		}
		return node
	}
	forest := make([]Node[T], 0, len(roots))
	for _, root := range roots {
		forest = append(forest, build(root))
	}
	if visited != len(items) {
		return nil, fmt.Errorf("collection: ciclo em Nest")
	}
	return forest, nil
}

type Traversal uint8

const (
	PreOrder Traversal = iota
	PostOrder
	Leaves
)

// ListNested walks a forest lazily, in preorder, postorder or leaves only.
func ListNested[T any](forest []Node[T], order Traversal) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		if order > Leaves {
			var zero T
			yield(zero, fmt.Errorf("collection: ordem de percurso inválida"))
			return
		}
		var walk func([]Node[T]) bool
		walk = func(nodes []Node[T]) bool {
			for _, node := range nodes {
				if order == PreOrder || order == Leaves && len(node.Children) == 0 {
					if !yield(node.Value, nil) {
						return false
					}
				}
				if !walk(node.Children) {
					return false
				}
				if order == PostOrder && !yield(node.Value, nil) {
					return false
				}
			}
			return true
		}
		walk(forest)
	}
}
