package nested

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestCaminhosSobreDocumentoJSON(t *testing.T) {
	var document any
	if err := json.Unmarshal([]byte(`{"items":[{"title":"a","none":null},{"title":"b"},7],"labels":{"z":"last","a":"first"}}`), &document); err != nil {
		t.Fatal(err)
	}
	if value, found := Get(document, "items.0.none"); value != nil || !found {
		t.Fatalf("chave nula: %v, %t", value, found)
	}
	for _, path := range []string{"", "items..title", "items.01.title", "items.-1", "items.9.title", "items.2.title"} {
		if _, found := Get(document, path); found {
			t.Errorf("Get encontrou %q", path)
		}
	}
	updated, err := Set(document, "items.1.title", "nova pauta")
	if err != nil {
		t.Fatal(err)
	}
	updated, err = Set(updated, "metadata.editor.name", "Lia")
	if err != nil {
		t.Fatal(err)
	}
	if value, found := Get(updated, "metadata.editor.name"); !found || value != "Lia" {
		t.Fatalf("mapas criados: %#v, %t", value, found)
	}
	for _, check := range []struct {
		input any
		path  string
		want  []any
	}{
		{document, "items.{n}.title", []any{"a", "b"}},
		{updated, "items.{n}.title", []any{"a", "nova pauta"}},
		{updated, "items.{n}.none", []any{nil}},
		{document, "labels.{s}", []any{"first", "last"}},
		{document, "missing.{n}", []any{}},
	} {
		if out, err := Extract(check.input, check.path); err != nil || !reflect.DeepEqual(out, check.want) {
			t.Errorf("Extract %q = %#v, %v", check.path, out, err)
		}
	}
	for _, invalid := range []string{"items.3.title", "items.{n}.title", "items.2.title", ".items"} {
		if _, err := Set(document, invalid, true); err == nil {
			t.Errorf("Set aceitou %q", invalid)
		}
	}
	if _, err := Extract(document, "items..title"); err == nil {
		t.Fatal("Extract aceitou segmento vazio")
	}
}

func TestNestPreservaIrmaosEValidaHierarquia(t *testing.T) {
	root, child, leaf := "root", "child", "leaf"
	tree, err := Nest([]Record[string, int]{
		{ID: child, Parent: &root, Value: 2},
		{ID: root, Value: 1},
		{ID: leaf, Parent: &root, Value: 3},
	})
	if err != nil || len(tree) != 1 || len(tree[0].Children) != 2 ||
		tree[0].Children[0].ID != child || tree[0].Children[1].ID != leaf || tree[0].Children[1].Children == nil {
		t.Fatalf("árvore = %+v, %v", tree, err)
	}
	for _, tc := range []struct {
		input []Record[string, int]
		want  string
	}{
		{[]Record[string, int]{{ID: root}, {ID: root}}, "duplicado"},
		{[]Record[string, int]{{ID: child, Parent: &root}}, "ausente"},
		{[]Record[string, int]{{ID: root}, {ID: child, Parent: &leaf}, {ID: leaf, Parent: &child}}, "ciclo"},
		{[]Record[string, int]{{ID: root, Parent: &root}}, "ciclo"},
	} {
		if out, err := Nest(tc.input); out != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Nest inválido = %v, %v (quer %q)", out, err, tc.want)
		}
	}
}
