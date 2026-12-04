package search

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestRebuildPublicaAliasDepoisDoRefresh(t *testing.T) {
	for _, fail := range []bool{false, true} {
		var paths []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			paths = append(paths, r.Method+" "+r.URL.Path)
			if r.URL.Path == "/catalog-v1/_doc/10" && fail {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
			if r.URL.Path == "/_aliases" {
				var body struct{ Actions []map[string]map[string]any }
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Actions) != 2 ||
					body.Actions[1]["add"]["index"] != "catalog-v1" || body.Actions[1]["add"]["alias"] != "catalog" {
					t.Errorf("ações do alias: %+v, %v", body, err)
				}
			}
			fmt.Fprint(w, `{"acknowledged":true}`)
		}))
		client, err := New(srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		index, err := OpenIndex[string](client, "catalog")
		if err != nil {
			t.Fatal(err)
		}
		err = index.Rebuild(t.Context(), "catalog-v1", Mapping{}, []Record[string]{{ID: "10", Document: "pauta"}})
		srv.Close()
		want := []string{"PUT /catalog-v1", "PUT /catalog-v1/_doc/10"}
		if fail {
			var response HTTPError
			if !errors.As(err, &response) || response.Status != 503 {
				t.Errorf("falha do backend: %v", err)
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, "POST /catalog-v1/_refresh", "POST /_aliases")
		}
		if !reflect.DeepEqual(paths, want) {
			t.Errorf("ordem da reindexação: %v, esperado %v", paths, want)
		}
	}
}

func TestSearchExigeTotalExatoEValidaJanela(t *testing.T) {
	// Cada chamada consome a própria resposta. A janela inválida fica local.
	replies := []string{
		`{"timed_out":false,"hits":{"total":{"value":3,"relation":"eq"},"hits":[{"_source":{"title":"pauta"}}]}}`,
		`{"timed_out":true,"hits":{"total":{"value":1,"relation":"eq"}}}`,
		`{"_shards":{"failed":1},"hits":{"total":{"value":1,"relation":"eq"}}}`,
		`{"hits":{"total":{"value":1,"relation":"gte"}}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["track_total_hits"] != true ||
			r.URL.Query().Get("allow_partial_search_results") != "false" || body["from"] != float64(2) {
			t.Errorf("busca inesperada: %v, %v, %s", body, err, r.URL)
		}
		if len(replies) == 0 {
			t.Error("a janela inválida chegou ao backend")
			w.WriteHeader(400)
			return
		}
		fmt.Fprint(w, replies[0])
		replies = replies[1:]
	}))
	defer srv.Close()
	type article struct{ Title string }
	client, _ := New(srv.URL, nil)
	index, _ := OpenIndex[article](client, "catalog")
	request := Request{From: 2, Size: 1}
	got, err := index.Search(t.Context(), request)
	if err != nil || got.Total != 3 || !reflect.DeepEqual(got.Documents, []article{{"pauta"}}) {
		t.Fatalf("busca: %+v, %v", got, err)
	}
	for range 3 {
		if _, err := index.Search(t.Context(), request); err == nil {
			t.Error("aceitou um resultado parcial")
		}
	}
	if _, err := index.Search(t.Context(), Request{From: 9999, Size: 2}); err == nil {
		t.Error("aceitou janela inválida")
	}
}
