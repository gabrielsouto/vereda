package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestLinksDeEdicaoChegamAoHostEAcaoCorretos(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := routes(db, orm.SQLite)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/edition-links", nil))
	var links map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &links); response.Code != 200 || err != nil {
		t.Fatalf("links: HTTP %d, %s, %v", response.Code, response.Body, err)
	}
	if links["by_name"] != "https://revista.example.org/portal/edicoes/10.json?q=pauta+recente" || links["by_destination"] != links["by_name"] {
		t.Fatalf("URLs reversas = %v", links)
	}
	for _, tc := range []struct{ key, edition string }{
		{"by_name", "revista"}, {"by_destination", "revista"}, {"archive", "arquivo"}, {"relative", "previa"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, links[tc.key], nil))
		var got editionResponse
		want := editionResponse{ID: 10, Title: "Primeira pauta", Edition: tc.edition, Query: "pauta recente"}
		if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || err != nil || got != want {
			t.Fatalf("%s: HTTP %d %s, %v, esperava %+v", tc.key, w.Code, w.Body, err, want)
		}
	}
	for _, target := range []string{
		"https://revista.example.org/portal/edicoes/-10.json",
		"https://revista.example.org/portal/edicoes/10.xml",
		"https://arquivo.example.org/portal/edicoes/10.txt",
		"https://outro.example.org/portal/edicoes/10.json",
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		if w.Code != 404 {
			t.Fatalf("%s retornou HTTP %d, %s", target, w.Code, w.Body)
		}
	}
}
