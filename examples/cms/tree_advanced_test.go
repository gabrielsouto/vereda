package main

import (
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestTreeAvancadoComEscopos(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	principal := orm.Tree[string]{
		DB: db, Dialect: orm.SQLite, LockTable: "tree_locks",
		Scope:      orm.TreeScope{Column: "tree_key", Value: "main", LockName: "categories"},
		Projection: orm.Projection[string]{Name: "categories", Columns: []string{"name"}, Targets: func(name *string) []any { return []any{name} }},
	}
	arquivo := principal
	arquivo.Scope = orm.TreeScope{Column: "tree_key", Value: "archive", LockName: "categories:archive"}
	criar := func(tree orm.Tree[string], name string, parent *int64) int64 {
		t.Helper()
		id, err := tree.Create(ctx, parent, orm.Column{Name: "name", Value: name})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	conferir := func(tree orm.Tree[string], expected ...string) {
		t.Helper()
		nodes, err := tree.All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(nodes))
		for _, node := range nodes {
			names = append(names, node.Data)
		}
		if !slices.Equal(names, expected) {
			t.Fatalf("árvore %s = %v, esperava %v", tree.Scope.Value, names, expected)
		}
		if valid, err := tree.Verify(ctx); err != nil || !valid {
			t.Fatalf("árvore %s inválida: %v, %v", tree.Scope.Value, valid, err)
		}
	}
	arch := criar(arquivo, "Arquivada", nil)
	criar(arquivo, "Filha arquivada", &arch)
	root := criar(principal, "Raiz", nil)
	a := criar(principal, "A", &root)
	a1 := criar(principal, "A1", &a)
	criar(principal, "B", &root)
	c := criar(principal, "C", &root)
	c1 := criar(principal, "C1", &c)
	c2 := criar(principal, "C2", &c1)
	if err := principal.Move(ctx, a, &arch); !errors.Is(err, orm.ErrTreeParent) {
		t.Fatalf("mudança entre escopos: %v", err)
	}
	if _, err := arquivo.Path(ctx, a); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("nó de outro escopo visível: %v", err)
	}
	if err := principal.Reorder(ctx, c, -100); err != nil {
		t.Fatal(err)
	}
	conferir(principal, "Raiz", "C", "C1", "C2", "A", "A1", "B")
	if err := principal.Remove(ctx, a); err != nil {
		t.Fatal(err)
	}
	path, err := principal.Path(ctx, a1)
	if err != nil || len(path) != 2 || path[0].ID != root || path[1].ID != a1 {
		t.Fatalf("caminho após promoção: %+v, %v", path, err)
	}
	if err := principal.DeleteBranch(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := principal.Path(ctx, c2); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("descendente do ramo removido: %v", err)
	}
	conferir(principal, "Raiz", "A1", "B")
	d := criar(principal, "D", &root)
	if err := principal.Reorder(ctx, d, -2); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE categories SET parent_id = ? WHERE id = ?", arch, a1); err != nil {
		t.Fatal(err)
	}
	if valid, err := principal.Verify(ctx); err != nil || valid {
		t.Fatalf("pai cruzado passou na verificação: %v, %v", valid, err)
	}
	if err := principal.Recover(ctx); !errors.Is(err, orm.ErrTreeStructure) {
		t.Fatalf("pai cruzado passou na recuperação: %v", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE categories SET parent_id = ?, lft = lft + 200 WHERE id = ?", root, a1); err != nil {
		t.Fatal(err)
	}
	if valid, err := principal.Verify(ctx); err != nil || valid {
		t.Fatalf("limite corrompido passou na verificação: %v, %v", valid, err)
	}
	if err := principal.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	conferir(principal, "Raiz", "A1", "B", "D")
	conferir(arquivo, "Arquivada", "Filha arquivada")
}
