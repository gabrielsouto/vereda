package main

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestTreeBasico(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tree := orm.Tree[string]{
		DB: db, Dialect: orm.SQLite, LockTable: "tree_locks",
		Projection: orm.Projection[string]{
			Name: "categories", Columns: []string{"name"}, Targets: func(name *string) []any { return []any{name} },
		},
	}
	newNode := func(name string, parent *int64) int64 {
		t.Helper()
		id, err := tree.Create(ctx, parent, orm.Column{Name: "name", Value: name})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	order := func(nodes []orm.TreeNode[string], err error, want ...int64) {
		t.Helper()
		var ids []int64
		for _, node := range nodes {
			ids = append(ids, node.ID)
		}
		if err != nil || !reflect.DeepEqual(ids, want) {
			t.Fatalf("IDs = %v, esperava %v (%v)", ids, want, err)
		}
	}
	root := newNode("Raiz", nil)
	other := newNode("Outra raiz", nil)
	child := newNode("Filho", &root)
	grandchild := newNode("Neto", &child)
	nodes, err := tree.All(ctx)
	order(nodes, err, root, child, grandchild, other)
	nodes, err = tree.Path(ctx, grandchild)
	order(nodes, err, root, child, grandchild)
	nodes, err = tree.Descendants(ctx, child)
	order(nodes, err, grandchild)
	nodes, err = tree.Descendants(ctx, grandchild)
	order(nodes, err)
	absent := int64(999)
	if _, err := tree.Descendants(ctx, absent); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("nó inexistente: %v", err)
	}
	if err := tree.Move(ctx, child, &other); err != nil {
		t.Fatal(err)
	}
	if err := tree.Move(ctx, child, &grandchild); !errors.Is(err, orm.ErrTreeCycle) {
		t.Fatalf("movimento cíclico: %v", err)
	}
	if err := tree.Move(ctx, child, &absent); !errors.Is(err, orm.ErrTreeParent) {
		t.Fatalf("pai inexistente: %v", err)
	}
	before, err := tree.All(ctx)
	order(before, err, root, other, child, grandchild)
	_, err = db.ExecContext(ctx, `CREATE TRIGGER fail_tree BEFORE UPDATE OF lft ON categories
		WHEN NEW.name = 'Neto' BEGIN SELECT RAISE(ABORT, 'falha de árvore'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if err := tree.Move(ctx, child, &root); err == nil {
		t.Fatal("esperava falha ao gravar uma posição")
	}
	after, err := tree.All(ctx)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("rollback mudou a árvore: %+v (%v)", after, err)
	}
	if _, err := db.ExecContext(ctx, "DROP TRIGGER fail_tree"); err != nil {
		t.Fatal(err)
	}
	if err := tree.Move(ctx, child, nil); err != nil {
		t.Fatal(err)
	}
	nodes, err = tree.Path(ctx, grandchild)
	order(nodes, err, child, grandchild)
}
