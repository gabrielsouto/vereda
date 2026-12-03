package web

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestErrorHandlerCorrelacionaDominioEPanic(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("/domain", JSON(func(*http.Request) (string, error) {
		return "", HTTPError{Status: 422, Message: "Informe uma revisão.", Cause: errors.New("causa privada")}
	}))
	mux.HandleFunc("/panic", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "0")
		w.Header().Set("Location", "/incorreta")
		w.Header().Set("ETag", `"antigo"`)
		panic("segredo do teste")
	})
	handler := (ErrorHandler{Logger: logger}).Middleware(mux)

	for _, tc := range []struct {
		path, body, cause string
		status            int
	}{
		{"/domain", `{"error":"Informe uma revisão."}`, "causa privada", 422},
		{"/panic", `{"error":"Erro interno"}`, "segredo do teste", 500},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.Header.Set("Accept", "application/json")
		r.Header.Set("X-Request-ID", "valor-do-cliente")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)

		id := w.Header().Get("X-Request-ID")
		if w.Code != tc.status || w.Body.String() != tc.body || id == "" || id == "valor-do-cliente" ||
			w.Header().Get("Location") != "" || w.Header().Get("Content-Length") != "" || w.Header().Get("ETag") != "" {
			t.Fatalf("HTTP %d %s, %v", w.Code, w.Body, w.Header())
		}
		if !strings.Contains(logs.String(), "request_id="+id) || !strings.Contains(logs.String(), tc.cause) {
			t.Fatalf("logger sem correlação para %s: %s", id, &logs)
		}
	}
	if !strings.Contains(logs.String(), "stack=") {
		t.Fatalf("panic sem pilha no log: %s", &logs)
	}
}

func TestErrorHandlerInterrompeRespostaJaIniciada(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := (ErrorHandler{Logger: logger}).Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("início"))
		panic("fim abrupto")
	}))
	w := httptest.NewRecorder()
	defer func() {
		if recover() != http.ErrAbortHandler || w.Body.String() != "início" || !strings.Contains(logs.String(), "fim abrupto") {
			t.Fatalf("resposta parcial = %q, log = %s", w.Body.String(), &logs)
		}
	}()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
}
