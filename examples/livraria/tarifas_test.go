package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/examples/livraria/data"
	"github.com/gabrielsouto/vereda/examples/livraria/model/table"
	"github.com/gabrielsouto/vereda/orm"
)

func bancoFicticio(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err := data.Prepare(t.Context(), db, 8, "sqlite"); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestTarifasCompostasEPersistenciaEmLote(t *testing.T) {
	db := bancoFicticio(t)
	h := routes(db, orm.SQLite, true)
	call := func(method, path, payload, want string, code int) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code || w.Body.String() != want {
			t.Fatalf("%s %s: HTTP %d %s", method, path, w.Code, w.Body)
		}
	}
	const key = "/tarifas/1/2025-01-02"
	const original = `{"editora_id":1,"vigente_em":"2025-01-02","valor":"99999999999999.1234","ativa":true,"observacao":null}`
	call(http.MethodGet, key, "", original, 200)
	call(http.MethodPut, key, `{"observacao":"Chave composta"}`, strings.Replace(original, "null", `"Chave composta"`, 1), 200)
	call(http.MethodPut, key, `{"observacao":null}`, original, 200)
	call(http.MethodGet, "/tarifas/2/2025-01-02", "", `{"editora_id":2,"vigente_em":"2025-01-02","valor":"10.0010","ativa":false,"observacao":""}`, 200)
	const prefix = `{"editora_id":1,"desativar_ate":"2025-06-30","excluir_ate":"2025-01-01","inserir":[{"vigente_em":"2026-02-01","valor":"0.001","ativa":false},`
	call(http.MethodPost, "/tarifas/lote", prefix+`{"vigente_em":"2025-01-02","valor":"5","ativa":true}]}`, `{"error":"Erro interno"}`, 500)
	// Verifica fisicamente se a linha desativada e depois excluída voltou e se a
	// primeira linha da inserção que falhou permaneceu ausente.
	var total, ativas int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*), SUM(ativa) FROM tarifa_editora WHERE editora_id = 1").Scan(&total, &ativas); err != nil || total != 3 || ativas != 3 {
		t.Fatalf("estado após rollback = %d linhas, %d ativas, %v", total, ativas, err)
	}
	call(http.MethodGet, key, "", original, 200)
	call(http.MethodPost, "/tarifas/lote", prefix+`{"vigente_em":"2026-02-02","valor":"21","ativa":true}]}`, `{"atualizadas":2,"excluidas":1,"inseridas":2}`, 200)
	call(http.MethodGet, "/tarifas/1/2025-01-01", "", `{"error":"Recurso não encontrado"}`, 404)
	call(http.MethodGet, key, "", strings.Replace(original, "true", "false", 1), 200)
	call(http.MethodGet, "/tarifas/1/2026-02-01", "", `{"editora_id":1,"vigente_em":"2026-02-01","valor":"0.0010","ativa":false,"observacao":null}`, 200)
}

func TestInsertManyReverteComandosAnterioresDoLote(t *testing.T) {
	db := bancoFicticio(t)
	tarifas := table.NewTarifas(db)
	rows := make([][]any, 0, 201)
	start := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 200; i++ {
		date := orm.Date(start.AddDate(0, 0, i).Format(time.DateOnly))
		rows = append(rows, []any{int64(1), date, orm.Decimal("1.0000"), true, nil})
	}
	// A primeira parte executa com sucesso. A chave duplicada só chega à segunda.
	if n, err := tarifas.InsertMany(t.Context(), tarifas.Columns, append(rows, rows[0])...); n != 0 || err == nil {
		t.Fatalf("lote duplicado retornou %d, %v", n, err)
	}
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM tarifa_editora").Scan(&count); err != nil || count != 4 {
		t.Fatalf("lote deixou %d tarifas, %v", count, err)
	}
	if n, err := tarifas.InsertMany(t.Context(), tarifas.Columns, rows...); n != 200 || err != nil {
		t.Fatalf("lote válido retornou %d, %v", n, err)
	}
	if n, err := tarifas.DeleteByKey(t.Context(), orm.Key{int64(1), orm.Date("2028-01-01")}); n != 1 || err != nil {
		t.Fatalf("exclusão por chave retornou %d, %v", n, err)
	}
	if _, err := tarifas.DeleteByKey(t.Context(), orm.Key{int64(2)}); err == nil {
		t.Fatal("chave incompleta aceita")
	}
	if _, err := tarifas.DeleteAll(t.Context(), orm.Predicate{}); err == nil {
		t.Fatal("exclusão sem filtro aceita")
	}
}
