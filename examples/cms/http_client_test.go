package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiagnosticoHTTPUsaClienteDoFramework(t *testing.T) {
	var calls atomic.Int32
	catalog := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"header": r.Header.Get("X-Editorial-Source")})
	}))
	defer catalog.Close()
	secure := httptest.NewTLSServer(http.NotFoundHandler())
	defer secure.Close()
	mux := http.NewServeMux()
	// A rejeição de certificado deve ser observável mesmo em máquinas sob carga.
	registerHTTPClientDemo(mux, catalog.URL, secure.URL, 10*time.Second)
	for _, tc := range []struct {
		path string
		want networkReport
	}{
		{"cancel", networkReport{Outcome: "canceled"}},
		{"retry", networkReport{Status: 200, Attempts: 2, Outcome: "response", Header: "vereda-lab"}},
		{"certificate", networkReport{Attempts: 1, Outcome: "certificate"}},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/network-check/"+tc.path, nil))
		var got networkReport
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 || got != tc.want {
			t.Fatalf("%s: HTTP %d %s, %v; esperava %+v", tc.path, w.Code, w.Body, err, tc.want)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("servidor recebeu %d requisições", calls.Load())
	}
}
