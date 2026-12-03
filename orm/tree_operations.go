package orm

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
)

// Reorder desloca o nó e seu ramo entre os irmãos. Um passo negativo sobe e
// um passo positivo desce. O deslocamento é limitado ao primeiro ou último irmão.
func (t Tree[T]) Reorder(ctx context.Context, id int64, steps int) error {
	return t.write(ctx, func(db Queryer, nodes []treePosition) error {
		i := indexTreeNode(nodes, id)
		if i < 0 {
			return sql.ErrNoRows
		}
		if !validTree(nodes) {
			return ErrTreeStructure
		}
		var siblings []int
		position := 0
		for j, node := range nodes {
			if parentKey(node.parent) == parentKey(nodes[i].parent) {
				if j == i {
					position = len(siblings)
				}
				siblings = append(siblings, j)
			}
		}
		target := position + max(-position, min(steps, len(siblings)-1-position))
		if target == position {
			return nil
		}
		ordered := make([]treePosition, len(siblings))
		for index, j := range siblings {
			ordered[index] = nodes[j]
		}
		moved := ordered[position]
		ordered = slices.Insert(slices.Delete(ordered, position, position+1), target, moved)
		for index, j := range siblings {
			nodes[j] = ordered[index]
		}
		return t.reindex(ctx, db, nodes)
	})
}

// Remove apaga somente o nó. Seus filhos sobem uma posição na hierarquia,
// mantendo a ordem na posição antes ocupada pelo ramo.
func (t Tree[T]) Remove(ctx context.Context, id int64) error { return t.remove(ctx, id, false) }

// DeleteBranch remove o nó e todos os seus descendentes de baixo para cima.
func (t Tree[T]) DeleteBranch(ctx context.Context, id int64) error { return t.remove(ctx, id, true) }

func (t Tree[T]) remove(ctx context.Context, id int64, branch bool) error {
	return t.write(ctx, func(db Queryer, nodes []treePosition) error {
		i := indexTreeNode(nodes, id)
		if i < 0 {
			return sql.ErrNoRows
		}
		if !validTree(nodes) {
			return ErrTreeStructure
		}
		anchor := nodes[i]
		end := i + 1
		if branch {
			for end < len(nodes) && nodes[end].left < anchor.right {
				end++
			}
		} else {
			for j := i + 1; j < len(nodes) && nodes[j].left < anchor.right; j++ {
				if nodes[j].parent != nil && *nodes[j].parent == id {
					if err := t.updateNode(ctx, db, nodes[j].id, Column{"parent_id", anchor.parent}); err != nil {
						return err
					}
					nodes[j].parent = anchor.parent
				}
			}
		}
		table := Table[T]{DB: db, Projection: t.Projection}
		for j := end - 1; j >= i; j-- {
			if _, err := table.DeleteAll(ctx, t.mutationFilter(nodes[j].id)); err != nil {
				return err
			}
		}
		return t.reindex(ctx, db, slices.Delete(nodes, i, end))
	})
}

// Verify confere os limites do conjunto aninhado e os vínculos parent_id.
func (t Tree[T]) Verify(ctx context.Context) (bool, error) {
	if err := t.validate(); err != nil {
		return false, err
	}
	nodes, err := t.positions(ctx, t.DB)
	return err == nil && validTree(nodes), err
}

// Recover recompõe os limites a partir de parent_id em ordem de ID por nível.
// Uma relação cíclica ou um pai fora do escopo exige corrigir parent_id primeiro.
func (t Tree[T]) Recover(ctx context.Context) error {
	return t.write(ctx, func(db Queryer, nodes []treePosition) error {
		slices.SortFunc(nodes, func(a, b treePosition) int { return cmp.Compare(a.id, b.id) })
		return t.reindex(ctx, db, nodes)
	})
}
