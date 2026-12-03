package web

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestHTTPSUsaHostConfiguradoEConfiaApenasNoProxyDado(t *testing.T) {
	policy := HTTPS{Host: "cms.example.org", HSTS: "max-age=86400", TrustedProxies: []netip.Prefix{
		netip.MustParsePrefix("192.0.2.0/24"),
	}}
	handler := policy.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range []struct {
		method, scheme, remote, proxy string
		status                        int
	}{
		{"GET", "http", "203.0.113.1:8000", "https", 308},
		{"GET", "http", "192.0.2.1:8000", "https", 204},
		{"GET", "https", "203.0.113.1:8000", "", 204},
		{"POST", "http", "203.0.113.1:8000", "", 400},
	} {
		request := httptest.NewRequest(tc.method, tc.scheme+"://nao-usar.example.org/artigos/a%2Fb?q=x%2By", nil)
		request.RemoteAddr = tc.remote
		if tc.proxy != "" {
			request.Header.Set("X-Forwarded-Proto", tc.proxy)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, request)
		if w.Code != tc.status || (w.Header().Get("Strict-Transport-Security") == policy.HSTS) != (tc.status == 204) {
			t.Fatalf("%+v: HTTP %d, %v", tc, w.Code, w.Header())
		}
		if tc.status == 308 && w.Header().Get("Location") != "https://cms.example.org/artigos/a%2Fb?q=x%2By" {
			t.Fatalf("Location indevido: %v", w.Header())
		}
	}
}

func TestCSPReportOnlyMantemPoliticaAtivaExistente(t *testing.T) {
	policy := SecurityHeaders{CSP: "default-src 'none'", CSPReportOnly: true, NoSniff: true}
	handler := policy.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	w := httptest.NewRecorder()
	w.Header().Set("Content-Security-Policy", "default-src 'self'")
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Header().Get("Content-Security-Policy") != "default-src 'self'" ||
		w.Header().Get("Content-Security-Policy-Report-Only") != policy.CSP ||
		w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("cabeçalhos inesperados: %v", w.Header())
	}
}

func TestHTTPSAnunciaHSTSEmConexaoTLS(t *testing.T) {
	server := httptest.NewTLSServer((HTTPS{Host: "cms.example.org", HSTS: "max-age=86400"}).Middleware(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
	))
	defer server.Close()
	resp, err := server.Client().Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 204 || resp.TLS == nil || resp.Header.Get("Strict-Transport-Security") != "max-age=86400" {
		t.Fatalf("resposta HTTPS: HTTP %d, %v", resp.StatusCode, resp.Header)
	}
}
