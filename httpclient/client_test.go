package httpclient

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryRespeitaLimiteCabecalhosECorpo(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "pauta" || r.Header.Get("X-Source") != "app" || r.Header.Get("X-Default") != "lab" {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(503)
	}))
	defer upstream.Close()
	client := New(Options{
		Headers: http.Header{"x-source": {"default"}, "X-Default": {"lab"}},
		Retry: Retry{MaxAttempts: 3, ShouldRetry: func(method string, status int, err error) bool {
			return method == http.MethodPost && status == 503 && err == nil
		}},
	})
	for _, tc := range []struct{ replay, attempts int }{{1, 3}, {0, 1}} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, upstream.URL, strings.NewReader("pauta"))
		if err != nil {
			t.Fatal(err)
		}
		if tc.replay == 0 {
			req.GetBody = nil
		}
		req.Header.Set("X-Source", "app")
		result, err := client.Do(req)
		if result.Response != nil {
			result.Response.Body.Close()
		}
		if err != nil || result.Response == nil || result.Response.StatusCode != 503 || result.Attempts != tc.attempts {
			t.Fatalf("resultado: %+v, %v", result, err)
		}
		if req.Header.Get("X-Default") != "" {
			t.Fatal("cliente alterou os cabeçalhos originais")
		}
	}
	if calls.Load() != 4 {
		t.Fatalf("servidor recebeu %d requisições", calls.Load())
	}
}

func TestClienteInterrompeRequisicaoEmAndamento(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		started := make(chan struct{})
		upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
		}))
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, upstream.URL, nil)
		options := Options{}
		wantErr := context.Canceled
		if timeout {
			options.Timeout = 250 * time.Millisecond
			wantErr = context.DeadlineExceeded
		} else {
			go func() {
				select {
				case <-started:
					cancel()
				case <-ctx.Done():
				}
			}()
		}
		result, err := New(options).Do(req)
		cancel()
		upstream.Close()
		if !errors.Is(err, wantErr) || result.Attempts != 1 {
			t.Fatalf("timeout=%t, resultado=%+v, erro=%v", timeout, result, err)
		}
	}
}

func TestClienteCancelaDuranteEsperaEntreTentativas(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(503)
	}))
	defer upstream.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ready := make(chan struct{})
	client := New(Options{Retry: Retry{MaxAttempts: 2, Delay: time.Hour, ShouldRetry: func(string, int, error) bool {
		close(ready)
		return true
	}}})
	go func() {
		select {
		case <-ready:
			cancel()
		case <-ctx.Done():
		}
	}()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, upstream.URL, nil)
	result, err := client.Do(req)
	if !errors.Is(err, context.Canceled) || result.Attempts != 1 || result.Response != nil {
		t.Fatalf("cancelamento durante retry: %+v, %v", result, err)
	}
}

func TestClienteRespeitaTLSERedirect(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/ok", 302)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	var untrusted x509.UnknownAuthorityError
	if result, err := New(Options{}).Do(req); !errors.As(err, &untrusted) || result.Attempts != 1 {
		t.Fatalf("certificado sem confiança: %+v, %v", result, err)
	}
	for _, tc := range []struct {
		check  func(*http.Request, []*http.Request) error
		status int
	}{{nil, 204}, {func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, 302}} {
		client := New(Options{Transport: server.Client().Transport, CheckRedirect: tc.check})
		result, err := client.Do(req)
		if result.Response != nil {
			result.Response.Body.Close()
		}
		if err != nil || result.Response == nil || result.Response.StatusCode != tc.status || result.Attempts != 1 {
			t.Fatalf("redirect TLS: %+v, %v", result, err)
		}
	}
}
