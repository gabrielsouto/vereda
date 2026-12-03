package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

func TestLeituraDoGrafo(t *testing.T) {
	db := bancoFicticio(t)
	var baseline table.PedidoGrafo
	for _, strategy := range []string{"select", "subquery"} {
		recorded := &recordingDB{DB: db}
		w := httptest.NewRecorder()
		path := "/pedidos/1/grafo?estrategia=" + strategy + "&minimo=2&notas_de=3"
		routes(recorded, orm.SQLite, false).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		var got table.PedidoGrafo
		if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || err != nil || recorded.queries != 3 {
			t.Fatalf("%s: HTTP %d, %d consultas, %s (%v)", strategy, w.Code, recorded.queries, w.Body, err)
		}
		if got.ID != 1 || len(got.Itens) != 1 || got.Itens[0].LivroID != 1 ||
			len(got.Itens[0].Notas) != 1 || got.Itens[0].Notas[0].Texto != "Conferir a embalagem" {
			t.Fatalf("projeção filtrada inesperada: %+v", got)
		}
		if strategy == "select" {
			baseline = got
			if strings.Contains(recorded.statements[1], "IN (SELECT") {
				t.Fatal("select usou subconsulta")
			}
		} else if !reflect.DeepEqual(got, baseline) || !strings.Contains(recorded.statements[1], "IN (SELECT pedido.id") ||
			!strings.Contains(recorded.statements[2], "IN (SELECT item_pedido.id") {
			t.Fatalf("subquery divergiu: %+v, %v", got, recorded.statements)
		}
	}
}

func TestSubconsultaDeHasManyMantemJanelaDaPagina(t *testing.T) {
	db := &recordingDB{DB: bancoFicticio(t)}
	type order struct {
		id    int64
		items []table.ItemGrafo
	}
	root := orm.Table[order]{DB: db, Dialect: orm.SQLite, Projection: orm.Projection[order]{
		Name: "pedido", Columns: []string{"id"}, Targets: func(row *order) []any { return []any{&row.id} },
	}}
	items := orm.HasMany[order, table.ItemGrafo]{
		Target: orm.Projection[table.ItemGrafo]{
			Name: "item_pedido", Columns: []string{"id", "pedido_id"},
			Targets: func(row *table.ItemGrafo) []any { return []any{&row.ID, &row.PedidoID} },
		},
		ForeignKey: "pedido_id", Strategy: orm.AssociationSubquery,
		ID: func(row *order) int64 { return row.id }, OwnerID: func(row *table.ItemGrafo) int64 { return row.PedidoID },
		Set: func(row *order, items []table.ItemGrafo) { row.items = items },
	}
	q := root.Find().Contain(items).OrderByID()
	p, err := q.Paginate(t.Context(), orm.PageRequest{Page: 2, Limit: 1})
	if err != nil || len(p.Items) != 1 || p.Items[0].id != 2 || p.Items[0].items == nil || len(p.Items[0].items) != 0 || p.Paging.TotalCount != 2 {
		t.Fatalf("segunda página: %+v, %v", p, err)
	}
	if len(db.statements) != 3 || !strings.Contains(db.statements[1], "LIMIT @w0 OFFSET @w1") {
		t.Fatalf("janela ausente do SQL de associação: %v", db.statements)
	}
}

func TestGravacaoDoGrafoOmiteLimpaEReverte(t *testing.T) {
	db := bancoFicticio(t)
	if _, err := db.ExecContext(t.Context(), "PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	h := routes(db, orm.SQLite, true)
	call := func(method, body string, status int) table.PedidoGrafo {
		t.Helper()
		r := httptest.NewRequest(method, "/pedidos/1/grafo", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var graph table.PedidoGrafo
		if err := json.Unmarshal(w.Body.Bytes(), &graph); w.Code != status || err != nil {
			t.Fatalf("%s %s: HTTP %d, %s (%v)", method, body, w.Code, w.Body, err)
		}
		return graph
	}
	before := call(http.MethodGet, "", 200)
	update := call(http.MethodPut, `{"funcionario_id":3}`, 200)
	if update.FuncionarioID != 3 || !reflect.DeepEqual(before.Itens, update.Itens) {
		t.Fatalf("omissão de itens alterou os filhos: %+v", update)
	}
	update = call(http.MethodPut, `{"itens":[{"livro_id":1,"quantidade":7},{"livro_id":3,"quantidade":2,"notas":[]}]}`, 200)
	if len(update.Itens) != 2 || !reflect.DeepEqual(before.Itens[0].Notas, update.Itens[0].Notas) || len(update.Itens[1].Notas) != 0 {
		t.Fatalf("omissão ou limpeza de notas incorreta: %+v", update)
	}
	call(http.MethodPut, `{"funcionario_id":1,"itens":[{"livro_id":1,"quantidade":8,"notas":[{"funcionario_id":2,"texto":"Reverter"}]},{"livro_id":3,"quantidade":3,"notas":[{"funcionario_id":2147483647,"texto":"Autor ausente"}]}]}`, 500)
	if after := call(http.MethodGet, "", 200); !reflect.DeepEqual(after, update) {
		t.Fatalf("grafo após falha: %+v, esperava %+v", after, update)
	}
	if empty := call(http.MethodPut, `{"itens":[]}`, 200); empty.Itens == nil || len(empty.Itens) != 0 {
		t.Fatalf("coleção não foi limpa: %+v", empty)
	}
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM nota_item").Scan(&count); err != nil || count != 0 {
		t.Fatalf("notas órfãs após a limpeza: %d, %v", count, err)
	}
}
