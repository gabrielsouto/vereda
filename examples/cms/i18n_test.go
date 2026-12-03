package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestResumoEditorialLocalizaDadosECalendario(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mux := routes(db, orm.SQLite)
	english := editorialSummary{Locale: "en-US", Title: "Editorial summary", Articles: "3 articles", Calendar: "Editorial calendar",
		Views: "12,345", Number: "1,234.56", Budget: "R$ 1,234.56", Now: "02/28/2025 21:30",
		WeekStart: "2025-02-23", NextReview: "2025-03-31T09:00:00-04:00"}
	portuguese := editorialSummary{Locale: "pt-BR", Title: "Resumo editorial", Articles: "1 artigo", Calendar: "Editorial calendar",
		Views: "12.345", Number: "1.234,56", Budget: "R$ 1.234,56", Now: "28/02/2025 23:30",
		WeekStart: "2025-02-24", NextReview: "2025-03-31T09:00:00-03:00"}
	for _, tc := range []struct {
		query string
		want  editorialSummary
	}{
		{"?locale=en-US", english},
		{"?locale=fr-FR", english},
		{"?locale=pt-BR&article=10", portuguese},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/editorial-summary"+tc.query, nil))
		var actual editorialSummary
		if err := json.Unmarshal(w.Body.Bytes(), &actual); err != nil || w.Code != 200 || actual != tc.want {
			t.Errorf("%s: HTTP %d %+v, %v, esperava %+v", tc.query, w.Code, actual, err, tc.want)
		}
	}
}
