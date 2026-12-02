package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gabrielsouto/vereda/examples/livraria/data"
	"github.com/gabrielsouto/vereda/orm"
)

func TestCadastroCompleto(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(t.Context(), "PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	if err := data.Prepare(t.Context(), db, 8, "sqlite"); err != nil {
		t.Fatal(err)
	}
	handler := routes(db, orm.SQLite, true)
	call := func(method, path string, payload any, status int) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		res := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		handler.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s: HTTP %d, esperava %d: %s", method, path, res.Code, status, res.Body)
		}
		return res
	}
	readID := func(res *httptest.ResponseRecorder) int64 {
		t.Helper()
		var row struct{ ID int64 }
		if err := json.Unmarshal(res.Body.Bytes(), &row); err != nil || row.ID <= 0 {
			t.Fatalf("identificador inválido: %s (%v)", res.Body, err)
		}
		return row.ID
	}
	create := func(resource string, body map[string]any) string {
		t.Helper()
		path := "/api/" + resource
		res := call("POST", path, body, 201)
		want := fmt.Sprintf("%s/%d", path, readID(res))
		if location := res.Header().Get("Location"); location != want {
			t.Fatalf("Location = %q, esperava %q", location, want)
		}
		return want
	}

	for resource, payload := range map[string]map[string]any{
		"editoras":     {"nome": "Editora nova", "website": "https://example.org", "cnpj": "00000000000000", "endereco": "Rua fictícia"},
		"autores":      {"nome": "Autor novo"},
		"clientes":     {"nome": "Cliente novo", "cpf": "00000000000", "telefone": "0000000000"},
		"funcionarios": {"nome": "Funcionário novo", "cpf": "00000000000", "gerente_id": 1},
		"habilitacoes": {"numero": "00000000009", "categoria": "AB", "funcionario_id": 3},
		"autorias":     {"autor_id": 200, "livro_id": 4},
		"itens":        {"pedido_id": 2, "livro_id": 4, "quantidade": 2},
	} {
		t.Run(resource, func(t *testing.T) {
			path := create(resource, payload)
			call("GET", path, nil, 200)
			call("PUT", path, payload, 200)
			call("DELETE", path, nil, 204)
			call("GET", path, nil, 404)
		})
	}

	livro := map[string]any{
		"titulo": "Livro de teste", "preco": "9999999999999999.99", "isbn": "1234567890123",
		"edicao": 2, "ano_publicacao": "2025", "editora_id": 1, "autor_ids": []int64{1, 2},
	}
	livroPath := create("livros", livro)
	livroID := readID(call("GET", livroPath, nil, 200))
	if got := call("GET", livroPath, nil, 200).Body.Bytes(); !bytes.Contains(got, []byte(livro["preco"].(string))) {
		t.Fatalf("preço perdeu precisão: %s", got)
	}
	call("POST", "/api/livros", livro, 409)
	call("DELETE", "/api/editoras/1", nil, 409)
	for _, path := range []string{livroPath + "/relacoes/editora", livroPath + "/relacoes/autores", "/api/autores/1/relacoes/livros"} {
		call("GET", path, nil, 200)
	}
	livro["autor_ids"] = []int64{2, 2000}
	call("PUT", livroPath, livro, 422)
	associacoes := call("GET", livroPath, nil, 200)
	if !bytes.Contains(associacoes.Body.Bytes(), []byte(`"autor_ids":[1,2]`)) {
		t.Fatalf("rollback da autoria falhou: %s", associacoes.Body)
	}

	pedido := map[string]any{"data": "2026-01-09T10:20:30", "cliente_id": 1, "funcionario_id": 3,
		"itens": []map[string]int64{{"livro_id": livroID, "quantidade": 2}, {"livro_id": 2000, "quantidade": 1}}}
	call("POST", "/api/pedidos", pedido, 422)
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM pedido").Scan(&count); err != nil || count != 2 {
		t.Fatalf("pedido inválido deveria reverter: %d (%v)", count, err)
	}
	pedido["itens"] = []map[string]int64{{"livro_id": livroID, "quantidade": 2}}
	pedidoPath := create("pedidos", pedido)
	call("DELETE", pedidoPath, nil, 409)
	call("DELETE", livroPath, nil, 409)
	pedido["itens"] = []map[string]int64{{"livro_id": livroID, "quantidade": 5}}
	antes := call("GET", pedidoPath+"/relacoes/itens", nil, 200)
	call("PUT", pedidoPath, pedido, 200)
	depois := call("GET", pedidoPath+"/relacoes/itens", nil, 200)
	var a, b struct {
		Registros []struct{ ID, Quantidade int64 }
	}
	if json.Unmarshal(antes.Body.Bytes(), &a) != nil || json.Unmarshal(depois.Body.Bytes(), &b) != nil ||
		len(a.Registros) != 1 || len(b.Registros) != 1 ||
		a.Registros[0].ID != b.Registros[0].ID || b.Registros[0].Quantidade != 5 {
		t.Fatalf("edição deve manter a identidade do item: %s, %s", antes.Body, depois.Body)
	}
	pedido["itens"] = []any{}
	call("PUT", pedidoPath, pedido, 200)
	call("DELETE", pedidoPath, nil, 204)
	livro["autor_ids"] = []int64{}
	call("PUT", livroPath, livro, 200)
	call("DELETE", livroPath, nil, 204)

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/autores", bytes.NewBufferString(`{"nome":"Negado"}`))
	req.Header.Set("Origin", "https://outra-origem.example")
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("gravação vinda de outra origem deu HTTP %d", res.Code)
	}
	res = httptest.NewRecorder()
	routes(db, orm.SQLite, false).ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/api/autores", nil))
	if res.Code != http.StatusForbidden {
		t.Fatalf("modo de leitura aceitou escrita: %d", res.Code)
	}
}
