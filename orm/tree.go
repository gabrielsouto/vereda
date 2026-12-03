package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

var (
	ErrTreeParent = errors.New("orm: pai da árvore inexistente")
	ErrTreeCycle  = errors.New("orm: a mudança criaria um ciclo na árvore")
)

// Tree usa id, parent_id, lft e rght, como o Tree do CakePHP.
// A projeção lê os demais campos. Os índices em parent_id e lft servem
// às consultas por ramo. LockTable tem uma linha por árvore, com name e token.
type Tree[T any] struct {
	DB        Queryer
	Dialect   Dialect
	LockTable string
	Projection[T]
}

type TreeNode[T any] struct {
	ID       int64
	ParentID *int64
	Data     T
}

type treePosition struct {
	id, left, right int64
	parent          *int64
}

func (t Tree[T]) All(ctx context.Context) ([]TreeNode[T], error) {
	return t.read(ctx, "", nil, false)
}

// Path lista os ancestrais da raiz até o próprio nó.
func (t Tree[T]) Path(ctx context.Context, id int64) ([]TreeNode[T], error) {
	return t.read(ctx, "n.lft <= anchor.lft AND n.rght >= anchor.rght", &id, false)
}

// Descendants lista os descendentes em ordem, sem incluir o próprio nó.
func (t Tree[T]) Descendants(ctx context.Context, id int64) ([]TreeNode[T], error) {
	return t.read(ctx, "n.lft >= anchor.lft AND n.rght <= anchor.rght", &id, true)
}

func (t Tree[T]) read(ctx context.Context, condition string, id *int64, omitAnchor bool) ([]TreeNode[T], error) {
	if err := t.validate(); err != nil {
		return nil, err
	}
	columns := "n.id, n.parent_id"
	if len(t.Columns) > 0 {
		columns += ", " + t.qualifiedColumns("n")
	}
	statement := "SELECT " + columns + " FROM " + t.Name + " AS n"
	var args []any
	if id != nil {
		// Ler também a âncora distingue uma folha de um nó inexistente.
		statement = "SELECT " + columns + " FROM " + t.Name + " AS anchor" +
			" INNER JOIN " + t.Name + " AS n ON " + condition + " WHERE anchor.id = @id"
		args = []any{sql.Named("id", *id)}
	}
	rows, err := t.DB.QueryContext(ctx, statement+" ORDER BY n.lft", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]TreeNode[T], 0)
	found := false
	for rows.Next() {
		found = true
		var node TreeNode[T]
		targets := []any{&node.ID, &node.ParentID}
		if t.Targets != nil {
			targets = append(targets, t.Targets(&node.Data)...)
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		if !omitAnchor || node.ID != *id {
			result = append(result, node)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if id != nil && !found {
		return nil, sql.ErrNoRows
	}
	return result, nil
}

// Create acrescenta uma raiz ou o último filho de parent e devolve o ID após o commit.
func (t Tree[T]) Create(ctx context.Context, parent *int64, columns ...Column) (int64, error) {
	for _, column := range columns {
		switch column.Name {
		case "id", "parent_id", "lft", "rght":
			return 0, fmt.Errorf("orm: coluna da árvore reservada %q", column.Name)
		}
	}
	var id int64
	err := t.write(ctx, func(db Queryer, nodes []treePosition) error {
		if parent != nil && indexTreeNode(nodes, *parent) < 0 {
			return ErrTreeParent
		}
		left := int64(len(nodes))*2 + 1
		columns := append(slices.Clone(columns), Column{"parent_id", parent}, Column{"lft", left}, Column{"rght", left + 1})
		table := Table[T]{DB: db, Dialect: t.Dialect, Projection: t.Projection}
		var err error
		id, err = table.InsertID(ctx, columns...)
		if err != nil {
			return err
		}
		return t.reindex(ctx, db, append(nodes, treePosition{id, left, left + 1, parent}))
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// Move acrescenta o ramo ao final do novo pai ou à lista de raízes.
func (t Tree[T]) Move(ctx context.Context, id int64, parent *int64) error {
	return t.write(ctx, func(db Queryer, nodes []treePosition) error {
		index := indexTreeNode(nodes, id)
		if index < 0 {
			return sql.ErrNoRows
		}
		node := nodes[index]
		if parent != nil {
			p := indexTreeNode(nodes, *parent)
			if p < 0 {
				return ErrTreeParent
			}
			if nodes[p].left >= node.left && nodes[p].right <= node.right {
				return ErrTreeCycle
			}
		}
		if parentKey(parent) == parentKey(node.parent) {
			return nil
		}
		table := Table[T]{DB: db, Dialect: t.Dialect, Projection: t.Projection}
		if err := table.UpdateByID(ctx, id, Column{"parent_id", parent}); err != nil {
			return err
		}
		node.parent = parent
		nodes = append(slices.Delete(nodes, index, index+1), node)
		return t.reindex(ctx, db, nodes)
	})
}

func parentKey(parent *int64) sql.NullInt64 {
	if parent == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *parent, Valid: true}
}

func indexTreeNode(nodes []treePosition, id int64) int {
	return slices.IndexFunc(nodes, func(node treePosition) bool { return node.id == id })
}

func (t Tree[T]) write(ctx context.Context, work func(Queryer, []treePosition) error) error {
	if err := t.validate(); err != nil {
		return err
	}
	if !identifier.MatchString(t.LockTable) {
		return fmt.Errorf("orm: tabela de bloqueio inválida %q", t.LockTable)
	}
	return transact(ctx, t.DB, true, func(db Queryer) error {
		result, err := db.ExecContext(ctx, "UPDATE "+t.LockTable+" SET token = 1 - token WHERE name = @name", sql.Named("name", t.Name))
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return fmt.Errorf("orm: a árvore %q exige uma linha de bloqueio", t.Name)
		}
		rows, err := db.QueryContext(ctx, "SELECT id, parent_id, lft, rght FROM "+t.Name+" ORDER BY lft")
		if err != nil {
			return err
		}
		nodes, err := scanList(rows, func(rows *sql.Rows, node *treePosition) error {
			return rows.Scan(&node.id, &node.parent, &node.left, &node.right)
		})
		if err != nil {
			return err
		}
		return work(db, nodes)
	})
}

func (t Tree[T]) reindex(ctx context.Context, db Queryer, nodes []treePosition) error {
	children := make(map[sql.NullInt64][]treePosition, len(nodes))
	for _, node := range nodes {
		key := parentKey(node.parent)
		children[key] = append(children[key], node)
	}
	var ordinal int64
	var visit func(sql.NullInt64) error
	visit = func(parent sql.NullInt64) error {
		for _, node := range children[parent] {
			ordinal++
			left := ordinal
			if err := visit(sql.NullInt64{Int64: node.id, Valid: true}); err != nil {
				return err
			}
			ordinal++
			if left != node.left || ordinal != node.right {
				_, err := db.ExecContext(ctx, "UPDATE "+t.Name+" SET lft = @lft, rght = @rght WHERE id = @id",
					sql.Named("lft", left), sql.Named("rght", ordinal), sql.Named("id", node.id))
				if err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(sql.NullInt64{}); err != nil {
		return err
	}
	if ordinal != int64(len(nodes))*2 {
		return errors.New("orm: árvore contém ciclo ou nó órfão")
	}
	return nil
}

func (t Tree[T]) validate() error {
	if t.DB == nil || !identifier.MatchString(t.Name) {
		return fmt.Errorf("orm: conexão ou tabela de árvore inválida %q", t.Name)
	}
	for _, column := range t.Columns {
		if !identifier.MatchString(column) {
			return fmt.Errorf("orm: coluna inválida %q", column)
		}
	}
	if len(t.Columns) > 0 && t.Targets == nil {
		return errors.New("orm: árvore exige destinos de leitura")
	}
	return nil
}
