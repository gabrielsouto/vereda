package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gabrielsouto/vereda/examples/livraria/controller"
	"github.com/gabrielsouto/vereda/examples/livraria/data"
	"github.com/gabrielsouto/vereda/orm"
)

func TestRelatorioLivrosPorEditora(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err := data.Prepare(t.Context(), db, 8, "sqlite"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query  string
		totals map[int64]int64
	}{
		{"", map[int64]int64{1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 1, 8: 1}},
		{"?ano=2002", map[int64]int64{2: 1}},
		{"?ano=1900", nil},
	} {
		recorded := &recordingDB{DB: db}
		res := httptest.NewRecorder()
		routes(recorded, orm.SQLite, false).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/relatorios/livros-por-editora"+tc.query, nil))
		var result controller.LivrosPorEditora
		if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil || res.Code != 200 || len(result.Editoras) != 20 || recorded.queries != 1 {
			t.Fatalf("%s: HTTP %d e %d consultas com %s (%v)", tc.query, res.Code, recorded.queries, res.Body, err)
		}
		for i, row := range result.Editoras {
			if row.ID != int64(i+1) || row.TotalLivros != tc.totals[row.ID] {
				t.Fatalf("%s: editora inesperada %+v", tc.query, row)
			}
		}
	}
	recorded := &recordingDB{DB: db}
	res := httptest.NewRecorder()
	routes(recorded, orm.SQLite, false).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/relatorios/livros-por-editora?ano=202x", nil))
	if res.Code != 422 || recorded.queries != 0 {
		t.Fatalf("ano inválido: HTTP %d e %d consultas", res.Code, recorded.queries)
	}
}

func TestRelatorioPrecosPorEditora(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err := data.Prepare(t.Context(), db, 40, "sqlite"); err != nil {
		t.Fatal(err)
	}
	const literal = "O'Hara_100%"
	if _, err := db.ExecContext(t.Context(), "UPDATE livro SET titulo = ?, preco = ? WHERE id = 1", literal, "101.90"); err != nil {
		t.Fatal(err)
	}
	prefix := "?editoras=1,10&titulo=" + url.QueryEscape(literal)
	selected := prefix + "&padrao=" + url.QueryEscape("Livro 00002_")
	nullGroup := `{"id":10,"total":null,"media":null,"menor":null,"maior":null}`
	for _, tc := range []struct {
		query, json string
		status, sql int
	}{
		{prefix, `{"editoras":[{"id":1,"total":101.9,"media":101.9,"menor":101.9,"maior":101.9},` + nullGroup + `]}`, 200, 1},
		{selected, `{"editoras":[{"id":1,"total":143.8,"media":71.9,"menor":41.9,"maior":101.9},` + nullGroup + `]}`, 200, 1},
		{selected + "&teto=70", `{"editoras":[` + nullGroup + `]}`, 200, 1},
		{"?editoras=", `{"editoras":[]}`, 200, 1},
		{"?editoras=1,,2", `{"errors":{"filtros":{"formato":"Filtros de preço inválidos"}}}`, 422, 0},
	} {
		recorded := &recordingDB{DB: db}
		res := httptest.NewRecorder()
		path := "/relatorios/precos-por-editora" + tc.query
		routes(recorded, orm.SQLite, false).ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		if res.Code != tc.status || res.Body.String() != tc.json || recorded.queries != tc.sql {
			t.Fatalf("%s: HTTP %d, %d consultas, %s", path, res.Code, recorded.queries, res.Body)
		}
	}
}

func TestRelatorioMovimentosPorCliente(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err := data.Prepare(t.Context(), db, 8, "sqlite"); err != nil {
		t.Fatal(err)
	}
	// Duas devoluções projetam o mesmo pedido. DISTINCT deve produzir uma linha.
	devolucoes := orm.Select(db, "devolucao", func(id *int64) []any { return []any{id} }, orm.Col("pedido_id"))
	ids, err := devolucoes.Distinct().All(t.Context())
	if err != nil || len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("pedidos distintos = %v, %v", ids, err)
	}
	for _, tc := range []struct {
		query string
		row   string
		total int
	}{
		{"?limit=1", `{"cliente_id":1,"movimentos":3,"unidades_devolvidas":3}`, 2},
		{"?unicos=1&limit=1", `{"cliente_id":1,"movimentos":1,"unidades_devolvidas":3}`, 2},
		{"?limit=1&page=2", `{"cliente_id":2,"movimentos":1,"unidades_devolvidas":null}`, 2},
		{"?unidades=2&minimo=2", `{"cliente_id":1,"movimentos":2,"unidades_devolvidas":2}`, 1},
		{"?cliente=Cliente%2002", `{"cliente_id":2,"movimentos":1,"unidades_devolvidas":null}`, 1},
		{"?unicos=1&minimo=2", "", 0},
	} {
		record := &recordingDB{DB: db}
		w := httptest.NewRecorder()
		routes(record, orm.SQLite, false).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/relatorios/movimentos-por-cliente"+tc.query, nil))
		var response struct {
			Clientes json.RawMessage `json:"clientes"`
			Paging   orm.Paging      `json:"paging"`
		}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil || w.Code != 200 || string(response.Clientes) != "["+tc.row+"]" || response.Paging.TotalCount != tc.total || record.queries != 2 {
			t.Fatalf("%s: HTTP %d, %d consultas, %s (%v)", tc.query, w.Code, record.queries, w.Body, err)
		}
	}
	for query, code := range map[string]int{"?minimo=2&limit=1&page=2": 404, "?minimo=0": 422} {
		w := httptest.NewRecorder()
		routes(db, orm.SQLite, false).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/relatorios/movimentos-por-cliente"+query, nil))
		if w.Code != code {
			t.Fatalf("%s: HTTP %d, esperava %d: %s", query, w.Code, code, w.Body)
		}
	}
}
