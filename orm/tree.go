package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	ErrTreeParent    = errors.New("orm: pai da árvore inexistente")
	ErrTreeCycle     = errors.New("orm: a mudança criaria um ciclo na árvore")
	ErrTreeStructure = errors.New("orm: árvore contém limites, ciclos ou pais inválidos")
)

// TreeScope separa árvores por igualdade em uma coluna da tabela. Cada valor
// exige um LockName distinto, previamente cadastrado na tabela de bloqueios.
type TreeScope struct {
	Column, Value, LockName string
}

// Tree usa id, parent_id, lft e rght, como o Tree do CakePHP.
// A projeção lê os demais campos. Os índices em parent_id e lft servem
// às consultas por ramo. LockTable tem uma linha por árvore, com name e token.
type Tree[T any] struct {
	DB        Queryer
	Dialect   Dialect
	LockTable string
	Scope     TreeScope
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
	if t.Scope.Column != "" {
		if id != nil {
			statement += " AND " + t.scopeSQL("anchor.") + " AND " + t.scopeSQL("n.")
		} else {
			statement += " WHERE " + t.scopeSQL("n.")
		}
		args = append(args, sql.Named("treeScope", t.Scope.Value))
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
		switch strings.ToLower(column.Name) {
		case "id", "parent_id", "lft", "rght":
			return 0, fmt.Errorf("orm: coluna da árvore reservada %q", column.Name)
		}
		if strings.EqualFold(column.Name, t.Scope.Column) {
			return 0, fmt.Errorf("orm: coluna de escopo reservada %q", column.Name)
		}
	}
	var id int64
	err := t.write(ctx, func(db Queryer, nodes []treePosition) error {
		if !validTree(nodes) {
			return ErrTreeStructure
		}
		if parent != nil && indexTreeNode(nodes, *parent) < 0 {
			return ErrTreeParent
		}
		left := int64(len(nodes))*2 + 1
		columns := append(slices.Clone(columns), Column{"parent_id", parent}, Column{"lft", left}, Column{"rght", left + 1})
		if t.Scope.Column != "" {
			columns = append(columns, Column{t.Scope.Column, t.Scope.Value})
		}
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
		if !validTree(nodes) {
			return ErrTreeStructure
		}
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
		if err := t.updateNode(ctx, db, id, Column{"parent_id", parent}); err != nil {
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
	lockName := t.Name
	if t.Scope.Column != "" {
		lockName = t.Scope.LockName
	}
	return transact(ctx, t.DB, true, func(db Queryer) error {
		result, err := db.ExecContext(ctx, "UPDATE "+t.LockTable+" SET token = 1 - token WHERE name = @name", sql.Named("name", lockName))
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return fmt.Errorf("orm: a árvore %q exige uma linha de bloqueio", lockName)
		}
		nodes, err := t.positions(ctx, db)
		if err != nil {
			return err
		}
		return work(db, nodes)
	})
}

func (t Tree[T]) scopeSQL(qualifier string) string {
	return qualifier + t.Scope.Column + " = @treeScope"
}

func (t Tree[T]) positions(ctx context.Context, db Queryer) ([]treePosition, error) {
	statement := "SELECT id, parent_id, lft, rght FROM " + t.Name
	var args []any
	if t.Scope.Column != "" {
		statement += " WHERE " + t.scopeSQL("")
		args = []any{sql.Named("treeScope", t.Scope.Value)}
	}
	rows, err := db.QueryContext(ctx, statement+" ORDER BY lft, id", args...)
	if err != nil {
		return nil, err
	}
	return scanList(rows, func(rows *sql.Rows, node *treePosition) error {
		return rows.Scan(&node.id, &node.parent, &node.left, &node.right)
	})
}

func treeBounds(nodes []treePosition) ([]treePosition, error) {
	children := make(map[sql.NullInt64][]int, len(nodes))
	for i, node := range nodes {
		key := parentKey(node.parent)
		children[key] = append(children[key], i)
	}
	layout := slices.Clone(nodes)
	var ordinal int64
	var visit func(sql.NullInt64)
	visit = func(parent sql.NullInt64) {
		for _, i := range children[parent] {
			ordinal++
			layout[i].left = ordinal
			visit(sql.NullInt64{Int64: layout[i].id, Valid: true})
			ordinal++
			layout[i].right = ordinal
		}
	}
	visit(sql.NullInt64{})
	if ordinal != int64(len(nodes))*2 {
		return nil, ErrTreeStructure
	}
	return layout, nil
}

func validTree(nodes []treePosition) bool {
	layout, err := treeBounds(nodes)
	return err == nil && slices.Equal(nodes, layout)
}

func (t Tree[T]) reindex(ctx context.Context, db Queryer, nodes []treePosition) error {
	layout, err := treeBounds(nodes)
	if err != nil {
		return err
	}
	for i, node := range layout {
		if node.left != nodes[i].left || node.right != nodes[i].right {
			if err := t.updateNode(ctx, db, node.id, Column{"lft", node.left}, Column{"rght", node.right}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t Tree[T]) mutationFilter(id int64) Predicate {
	where := Eq(Col("id"), Value(id))
	if t.Scope.Column != "" {
		where = And(where, Eq(Col(t.Scope.Column), Value(t.Scope.Value)))
	}
	return where
}

func (t Tree[T]) updateNode(ctx context.Context, db Queryer, id int64, columns ...Column) error {
	table := Table[T]{DB: db, Projection: t.Projection}
	_, err := table.UpdateAll(ctx, t.mutationFilter(id), columns...)
	return err
}

func (t Tree[T]) validate() error {
	if t.DB == nil || !identifier.MatchString(t.Name) {
		return fmt.Errorf("orm: conexão ou tabela de árvore inválida %q", t.Name)
	}
	if t.Scope != (TreeScope{}) {
		if !identifier.MatchString(t.Scope.Column) || t.Scope.LockName == "" || t.Scope.Value == "" {
			return errors.New("orm: escopo de árvore inválido")
		}
		switch strings.ToLower(t.Scope.Column) {
		case "id", "parent_id", "lft", "rght":
			return errors.New("orm: coluna de escopo reservada")
		}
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
