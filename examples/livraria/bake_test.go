package main

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/bake"
	"github.com/gabrielsouto/vereda/examples/livraria/data"
)

func TestBakeRelacoes(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if err := data.Prepare(t.Context(), db, 8, "sqlite"); err != nil {
		t.Fatal(err)
	}

	type key struct{ table, column string }
	keys := func(relations []bake.HasRelation) []key {
		out := make([]key, 0, len(relations))
		for _, relation := range relations {
			out = append(out, key{relation.Target, relation.ForeignKey})
		}
		return out
	}
	check := func(name string, one, many []key) map[string]string {
		t.Helper()
		table, err := bake.Introspect(t.Context(), db, "sqlite", name)
		if err != nil {
			t.Fatal(err)
		}
		if gotOne, gotMany := keys(table.HasOne), keys(table.HasMany); !slices.Equal(gotOne, one) || !slices.Equal(gotMany, many) {
			t.Fatalf("%s: HasOne = %v, HasMany = %v; esperava %v e %v", name, gotOne, gotMany, one, many)
		}
		files, err := bake.Generate("example.org/livraria", table)
		if err != nil {
			t.Fatal(err)
		}
		content := map[string]string{}
		for _, file := range files {
			content[file.Path] = string(file.Content)
		}
		return content
	}

	funcionario := check("funcionario", []key{{"habilitacao", "funcionario_id"}}, []key{{"funcionario", "gerente_id"}, {"nota_item", "funcionario_id"}, {"pedido", "funcionario_id"}})
	for path, snippets := range map[string][]string{
		"model/entity/funcionario.go": {"GerenteID *int64", "*Habilitacao", "[]Funcionario"},
		"model/table/funcionario.go": {
			"orm.HasOne[entity.Funcionario, entity.Habilitacao]", "orm.HasMany[entity.Funcionario, entity.Funcionario]",
			"orm.OptionalBelongsTo[entity.Funcionario, entity.Funcionario]",
			"ForeignKey: \"gerente_id\"", "return *e.GerenteID",
			"Contain(t.Gerente, t.Habilitacao, t.FuncionarioPorGerenteID, t.NotaItem, t.Pedido)",
		},
		"templates/Funcionario/view.html": {"{{with .Habilitacao}}", "{{range .FuncionarioPorGerenteID}}"},
		"templates/Funcionario/edit.html": {`{{.OptionalSelect "gerente_id" "Gerente" "Sem vínculo" $.Data.GerenteOptions}}`},
	} {
		content := strings.Join(strings.Fields(funcionario[path]), " ")
		for _, s := range snippets {
			if !strings.Contains(content, s) {
				t.Errorf("%s não contém %q", path, s)
			}
		}
	}
	pedido := check("pedido", nil, []key{{"devolucao", "pedido_id"}, {"item_pedido", "pedido_id"}})
	if !strings.Contains(pedido["model/table/pedido.go"], "orm.HasMany[entity.Pedido, entity.ItemPedido]") ||
		!strings.Contains(pedido["model/table/pedido.go"], "Contain(t.Cliente, t.Funcionario, t.Devolucao, t.ItemPedido)") ||
		!strings.Contains(pedido["model/table/pedido.go"], `t.ExistsIn("cliente_id", e.ClienteID,`) ||
		!strings.Contains(pedido["controller/pedido.go"], `orm.List(ctx, c.Pedido.DB, "cliente", "nome", "nome")`) ||
		!strings.Contains(pedido["templates/Pedido/add.html"], `{{.Select "cliente_id" "Cliente" "Selecione" $.Data.ClienteOptions}}`) ||
		!strings.Contains(pedido["templates/Pedido/view.html"], `href="/cliente/view/{{.ID}}">{{.Nome}}</a>`) ||
		!strings.Contains(pedido["templates/Pedido/view.html"], `href="/item_pedido/view/{{.ID}}"`) {
		t.Fatal("faltou gerar as relações, os campos de seleção ou os links do pedido")
	}
	if strings.Contains(pedido["templates/Pedido/add.html"], `.Select "data"`) ||
		!strings.Contains(pedido["templates/Pedido/add.html"], `.Input "data" "Data"`) {
		t.Fatal("o campo sem FK precisa continuar sendo um controle de texto")
	}

	// Um índice único parcial ou composto não torna a FK única por si só.
	// FKs compostas e referências a outra chave da origem não usam seu id.
	_, err = db.ExecContext(t.Context(), `
CREATE TABLE origem (id INTEGER PRIMARY KEY, codigo TEXT UNIQUE, UNIQUE(id, codigo));
CREATE TABLE filhos (id INTEGER PRIMARY KEY, origem_id INTEGER REFERENCES origem, outra_id INTEGER REFERENCES origem(id),
    UNIQUE(origem_id, outra_id));
CREATE UNIQUE INDEX parcial ON filhos(origem_id) WHERE outra_id IS NOT NULL;
CREATE UNIQUE INDEX expressao ON filhos(abs(outra_id));
CREATE TABLE detalhe (id INTEGER PRIMARY KEY REFERENCES origem(id));
CREATE TABLE composto (id INTEGER PRIMARY KEY, origem_id INTEGER, codigo TEXT,
    FOREIGN KEY(origem_id, codigo) REFERENCES origem(id, codigo));
CREATE TABLE alternativo (id INTEGER PRIMARY KEY, codigo TEXT REFERENCES origem(codigo));
CREATE TABLE sem_id (origem_id INTEGER REFERENCES origem(id));`)
	if err != nil {
		t.Fatal(err)
	}
	origem := check("origem", []key{{"detalhe", "id"}}, []key{{"filhos", "origem_id"}, {"filhos", "outra_id"}})
	if !strings.Contains(origem["model/table/origem.go"], "Contain(t.Detalhe, t.FilhosPorOrigemID, t.FilhosPorOutraID)") {
		t.Fatal("faltaram aliases distintos para as duas FKs da mesma tabela")
	}
	for _, nome := range []string{"composto", "alternativo"} {
		files := check(nome, nil, nil)
		if strings.Contains(files["model/table/"+nome+".go"], "orm.BelongsTo[") {
			t.Fatalf("%s: o Bake gerou uma associação incompatível com a PK id", nome)
		}
	}
}
