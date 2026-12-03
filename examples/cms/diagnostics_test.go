package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestDiagnosticoCentralizaDominioEPanicEmHTMLEJSON(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := routesWithDiagnostics(db, orm.SQLite, true, logger)
	for _, tc := range []struct {
		path, contentType, fragment string
		status                      int
	}{
		{"/diagnostics/domain", "application/json", `{"error":"A revisão já foi encerrada."}`, 409},
		{"/diagnostics/domain", "text/html", "<h1>A revisão já foi encerrada.</h1>", 409},
		{"/diagnostics/panic", "application/json", `{"error":"Erro interno"}`, 500},
		{"/diagnostics/panic", "text/html", "<h1>Erro interno</h1>", 500},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.Header.Set("Accept", tc.contentType)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		id := w.Header().Get("X-Request-ID")
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.fragment) ||
			!strings.HasPrefix(w.Header().Get("Content-Type"), tc.contentType) ||
			w.Header().Get("Content-Security-Policy") == "" || id == "" ||
			!strings.Contains(logs.String(), "request_id="+id) || strings.Contains(w.Body.String(), "detalhe privado") ||
			(tc.contentType == "text/html" && !strings.Contains(w.Body.String(), id)) {
			t.Fatalf("%s: HTTP %d, %v, %s", tc.path, w.Code, w.Header(), w.Body)
		}
	}

	w := httptest.NewRecorder()
	routesWithDiagnostics(db, orm.SQLite, false, logger).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/diagnostics/panic", nil))
	if w.Code != 404 {
		t.Fatalf("rota de diagnóstico fora do laboratório: HTTP %d, %s", w.Code, w.Body)
	}
}
