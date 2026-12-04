package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestProfileIsolaRequisicoesEConfiguracao(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	on := routesWithDiagnostics(db, orm.SQLite, true, slog.Default())
	var reports [2]profileReport
	var requests sync.WaitGroup
	for i, id := range []string{"10", "20"} {
		requests.Go(func() {
			w := httptest.NewRecorder()
			on.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/diagnostics/profile?article="+id, nil))
			var got profileReport
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
				t.Errorf("profile %s: HTTP %d, %s (%v)", id, w.Code, w.Body, err)
				return
			}
			reports[i] = got
			if got.Action != "Diagnostics.profile" || got.Route != "GET /diagnostics/profile" ||
				got.RequestID == "" || got.RequestID != w.Header().Get("X-Request-ID") ||
				w.Header().Get("Cache-Control") != "private, no-store" || got.DurationUS < 0 {
				t.Errorf("metadados do diagnóstico: %+v", got)
			}
			if len(got.Queries) != 1 || !strings.Contains(got.Queries[0].Statement, "articles.id = @lookup") || got.Queries[0].DurationUS < 0 {
				t.Errorf("consultas para %s: %+v", id, got.Queries)
			}
			if len(got.Cache) != 2 || got.Cache[0].Key != "article-"+id || got.Cache[1].Key != "article-"+id ||
				got.Cache[0].Hit || !got.Cache[1].Hit {
				t.Errorf("cache para %s: %+v", id, got.Cache)
			}
		})
	}
	requests.Wait()
	if reports[0].RequestID == reports[1].RequestID {
		t.Fatal("dois pedidos compartilharam o identificador")
	}
	off := routesWithDiagnostics(db, orm.SQLite, false, slog.Default())
	recorder := httptest.NewRecorder()
	off.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/diagnostics/profile?article=10", nil))
	if recorder.Code != 404 || strings.Contains(recorder.Body.String(), "duration_us") {
		t.Fatalf("diagnóstico desabilitado: HTTP %d, %s", recorder.Code, recorder.Body)
	}
}
