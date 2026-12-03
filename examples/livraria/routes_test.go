package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gabrielsouto/vereda/examples/livraria/controller"
	"github.com/gabrielsouto/vereda/examples/livraria/data"
	"github.com/gabrielsouto/vereda/examples/livraria/model/entity"
	"github.com/gabrielsouto/vereda/orm"
)

type recordingDB struct {
	*sql.DB
	queries    int
	statements []string
}

func TestRelacoes(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if err := data.Prepare(t.Context(), db, 8, "sqlite"); err != nil {
		t.Fatal(err)
	}
	recorded := &recordingDB{DB: db}
	handler := routes(recorded, orm.SQLite, false)
	read := func(path string, status, queries int, result any) {
		t.Helper()
		recorded.queries = 0
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		if res.Code != status || recorded.queries != queries {
			t.Fatalf("%s: HTTP %d e %d consultas: %s", path, res.Code, recorded.queries, res.Body)
		}
		if err := json.Unmarshal(res.Body.Bytes(), result); err != nil {
			t.Fatal(err)
		}
	}
	var pessoas []entity.Funcionario
	read("/funcionarios", 200, 3, &pessoas)
	if len(pessoas) != 3 || pessoas[0].Gerente != nil || pessoas[0].Habilitacao != nil ||
		pessoas[1].Gerente == nil || pessoas[1].Gerente.ID != 1 || pessoas[1].Habilitacao == nil ||
		pessoas[1].Habilitacao.Categoria != "B" || pessoas[2].Gerente == nil || pessoas[2].Gerente.ID != 1 ||
		pessoas[2].Habilitacao != nil {
		t.Fatalf("relações de funcionários incorretas: %+v", pessoas)
	}
	var pedido entity.Pedido
	read("/pedidos/1", 200, 2, &pedido)
	if pedido.Cliente.ID != 1 || pedido.Funcionario.ID != 2 || len(pedido.Itens) != 2 ||
		pedido.Itens[0].Livro.ID != 1 || pedido.Itens[1].Livro.ID != 3 || pedido.Itens[0].Quantidade != 2 {
		t.Fatalf("pedido com associações incorretas: %+v", pedido)
	}
	read("/pedidos/2", 200, 2, &pedido)
	if pedido.Itens == nil || len(pedido.Itens) != 0 {
		t.Fatalf("pedido sem itens incorreto: %+v", pedido)
	}
	var corpo map[string]string
	read("/pedidos/999", 404, 1, &corpo)
}

func (db *recordingDB) QueryContext(ctx context.Context, statement string, args ...any) (*sql.Rows, error) {
	db.queries++
	db.statements = append(db.statements, statement)
	return db.DB.QueryContext(ctx, statement, args...)
}

func TestLivros(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if err := data.Prepare(t.Context(), db, 44, "sqlite"); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		query  string
		ids    []int64
		total  int
		status int
		sql    int
	}{
		{"?limit=4", []int64{1, 2, 3, 4}, 44, 200, 3},
		{"?limit=8&page=2", []int64{9, 10, 11, 12, 13, 14, 15, 16}, 44, 200, 3},
		{"?editora_id=2", []int64{2, 22, 42}, 3, 200, 3},
		{"?editora_id=900", []int64{}, 0, 200, 2},
		{"?page=20", nil, 0, 404, 2},
	} {
		t.Run(tt.query, func(t *testing.T) {
			recorded := &recordingDB{DB: db}
			req := httptest.NewRequest(http.MethodGet, "/livros"+tt.query, nil)
			res := httptest.NewRecorder()
			routes(recorded, orm.SQLite, false).ServeHTTP(res, req)
			if res.Code != tt.status || recorded.queries != tt.sql {
				t.Fatalf("recebi HTTP %d e %d consultas: %s", res.Code, recorded.queries, res.Body)
			}
			if res.Code != http.StatusOK {
				return
			}
			var lista controller.ListaLivros
			if err := json.Unmarshal(res.Body.Bytes(), &lista); err != nil {
				t.Fatal(err)
			}
			ids := make([]int64, 0, len(lista.Livros))
			for _, livro := range lista.Livros {
				ids = append(ids, livro.ID)
				if livro.Editora.ID != livro.EditoraID || livro.Editora.Nome == "" ||
					livro.Autores == nil || len(livro.Autores) != int(livro.ID%4) {
					t.Fatalf("associações incorretas em %+v", livro)
				}
				for i, autor := range livro.Autores {
					if autor.Nome == "" || (i > 0 && livro.Autores[i-1].ID >= autor.ID) {
						t.Fatalf("autores fora da ordem em %+v", livro)
					}
				}
			}
			if lista.Livros == nil || !slices.Equal(ids, tt.ids) || lista.Paging.TotalCount != tt.total {
				t.Fatalf("página incorreta: %s", res.Body)
			}
		})
	}
}
