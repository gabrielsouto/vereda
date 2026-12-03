package nested

import "fmt"

// ID admite os identificadores inteiros ou textuais usados em uma hierarquia.
type ID interface {
	~string | ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

// Record é um item da lista plana. Parent nil indica uma raiz.
type Record[K ID, V any] struct {
	ID     K
	Parent *K
	Value  V
}

// Node é o resultado da transformação. Uma folha tem Children vazio.
type Node[K ID, V any] struct {
	ID       K            `json:"id"`
	Value    V            `json:"value"`
	Children []Node[K, V] `json:"children"`
}

// Nest monta uma floresta que preserva a ordem de entrada entre irmãos.
// IDs duplicados, pais ausentes e ciclos retornam erro.
func Nest[K ID, V any](records []Record[K, V]) ([]Node[K, V], error) {
	ids := make(map[K]struct{}, len(records))
	children := make(map[K][]Record[K, V])
	roots := make([]Record[K, V], 0)
	for _, record := range records {
		if _, exists := ids[record.ID]; exists {
			return nil, fmt.Errorf("nested: ID duplicado %v", record.ID)
		}
		ids[record.ID] = struct{}{}
		if record.Parent == nil {
			roots = append(roots, record)
		} else {
			parent := *record.Parent
			children[parent] = append(children[parent], record)
		}
	}
	for _, record := range records {
		if record.Parent != nil {
			if _, found := ids[*record.Parent]; !found {
				return nil, fmt.Errorf("nested: pai %v ausente para %v", *record.Parent, record.ID)
			}
		}
	}
	visited := 0
	var build func([]Record[K, V]) []Node[K, V]
	build = func(items []Record[K, V]) []Node[K, V] {
		result := make([]Node[K, V], 0, len(items))
		for _, record := range items {
			visited++
			result = append(result, Node[K, V]{record.ID, record.Value, build(children[record.ID])})
		}
		return result
	}
	result := build(roots)
	if visited != len(records) {
		return nil, fmt.Errorf("nested: ciclo na árvore")
	}
	return result, nil
}
