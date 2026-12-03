package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/logging"
	"github.com/gabrielsouto/vereda/orm"
)

func TestLogsSeguemORequestIDNaRequisicaoNoErroENaConsulta(t *testing.T) {
	ctx := t.Context()
	db, err := demoDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	dir := t.TempDir()
	logger, closeLogs, err := cmsLogger(dir)
	if err != nil {
		t.Fatal(err)
	}
	handler := logging.Requests(logger)(routesWithDiagnostics(orm.LogQueries(db, logger), orm.SQLite, true, logger))

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/diagnostics/logging?q=pauta&token=segredo-do-laboratorio", nil)
	r.Header.Set("Accept", "application/json")
	handler.ServeHTTP(w, r)
	closeLogs()
	id := w.Header().Get("X-Request-ID")
	if w.Code != http.StatusServiceUnavailable || id == "" || !strings.Contains(w.Body.String(), "Erro interno") {
		t.Fatalf("resposta %d %q (%q)", w.Code, w.Body.String(), id)
	}
	read := func(name string) []string {
		data, err := os.ReadFile(filepath.Join(dir, name+".log"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "segredo-do-laboratorio") {
			t.Fatalf("%s expôs a credencial:\n%s", name, data)
		}
		var lines []string
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
		return lines
	}
	for name, fragments := range map[string][]string{
		"request": {"level=INFO", "status=503", "token=xxxxx"},
		"error":   {"level=ERROR", "status=503", "índice de busca fora do ar"},
		"queries": {"level=DEBUG", "LIKE", "params=1"},
		"audit":   {"level=INFO", "q=pauta", "token=xxxxx", "results=1"},
	} {
		lines := read(name)
		if len(lines) != 1 {
			t.Fatalf("%s: esperava uma linha, recebi %d:\n%s", name, len(lines), strings.Join(lines, "\n"))
		}
		for _, fragment := range append(fragments, "request_id="+id) {
			if !strings.Contains(lines[0], fragment) {
				t.Errorf("%s: faltou %q em %s", name, fragment, lines[0])
			}
		}
	}
	if lines := read("debug"); len(lines) != 0 {
		t.Fatalf("debug só recebe registros sem canal:\n%s", strings.Join(lines, "\n"))
	}
}
