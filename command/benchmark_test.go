package command_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gabrielsouto/vereda/command"
	"github.com/gabrielsouto/vereda/console"
)

func TestBenchmarkSequencial(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Write([]byte("edição"))
	}))
	defer server.Close()
	run := program(t, command.Benchmark)
	code, out, errs := run("", "benchmark", server.URL, "--n", "3", "--t", "5")
	if code != console.ExitOK || calls.Load() != 3 || !strings.Contains(out, "Requisições concluídas: 3\n") ||
		!strings.Contains(out, "Desvio padrão amostral:") || errs != "" {
		t.Fatalf("benchmark: %d, %d chamadas, %q %q", code, calls.Load(), out, errs)
	}
	if code, _, _ := run("", "benchmark", server.URL, "--n", "0"); code != console.ExitError || calls.Load() != 3 {
		t.Fatalf("contagem inválida: %d, %d chamadas", code, calls.Load())
	}
	if code, _, _ := run("", "benchmark", server.URL, "--n", "1"); code != console.ExitError || calls.Load() != 3 {
		t.Fatalf("amostra insuficiente: %d, %d chamadas", code, calls.Load())
	}
	if code, _, _ := run("", "benchmark", server.URL, "--t", "0.5"); code != console.ExitError || calls.Load() != 3 {
		t.Fatalf("tempo insuficiente: %d, %d chamadas", code, calls.Load())
	}
	if code, out, _ := run("", "benchmark", server.URL, "--n", "2", "-q"); code != 0 || calls.Load() != 5 || out != "" {
		t.Fatalf("modo silencioso: %d, %d chamadas, %q", code, calls.Load(), out)
	}
	if code, out, _ := run("", "benchmark", server.URL, "--n", "2", "-v"); code != 0 || calls.Load() != 7 || !strings.Contains(out, server.URL) {
		t.Fatalf("modo verboso: %d, %d chamadas, %q", code, calls.Load(), out)
	}
}
