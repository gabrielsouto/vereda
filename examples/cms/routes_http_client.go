package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/gabrielsouto/vereda/httpclient"
	"github.com/gabrielsouto/vereda/web"
)

type networkReport struct {
	Status   int    `json:"status"`
	Attempts int    `json:"attempts"`
	Outcome  string `json:"outcome"`
	Header   string `json:"header,omitempty"`
}

func registerHTTPClientDemo(mux *http.ServeMux, origin, secureOrigin string, timeout time.Duration) {
	plain := fixtureOrigin(origin, "http")
	secure := fixtureOrigin(secureOrigin, "https")
	if plain == "" || secure == "" {
		return
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	client := httpclient.New(httpclient.Options{
		Timeout: timeout, Transport: transport, Headers: http.Header{"X-Editorial-Source": {"vereda-lab"}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Retry: httpclient.Retry{
			MaxAttempts: 3,
			ShouldRetry: func(method string, status int, err error) bool {
				return method == http.MethodGet && err == nil && status == http.StatusServiceUnavailable
			},
		},
	})
	mux.HandleFunc("GET /network-check/{scenario}", web.JSON(func(r *http.Request) (networkReport, error) {
		scenario := r.PathValue("scenario")
		base, path, ctx := plain, "/"+scenario, r.Context()
		switch scenario {
		case "ok", "unavailable", "retry", "redirect", "timeout":
		case "certificate":
			base, path = secure, "/ok"
		case "cancel":
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			ctx, path = canceled, "/ok"
		default:
			return networkReport{}, web.ErrNotFound
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			return networkReport{}, err
		}
		request.Header.Set("X-Fixture-Run", rand.Text())
		result, err := client.Do(request)
		report := networkReport{Attempts: result.Attempts, Outcome: "response"}
		if err != nil {
			var certificate x509.UnknownAuthorityError
			switch {
			case errors.Is(err, context.Canceled):
				report.Outcome = "canceled"
			case errors.Is(err, context.DeadlineExceeded):
				report.Outcome = "timeout"
			case errors.As(err, &certificate):
				report.Outcome = "certificate"
			default:
				return report, err
			}
			return report, nil
		}
		defer result.Response.Body.Close()
		report.Status = result.Response.StatusCode
		if report.Status == 200 {
			var payload struct{ Header string }
			if err := json.NewDecoder(result.Response.Body).Decode(&payload); err != nil {
				return report, err
			}
			report.Header = payload.Header
		}
		return report, nil
	}))
}

func fixtureOrigin(input, scheme string) string {
	u, err := url.Parse(input)
	if err != nil || u.Scheme != scheme || u.Hostname() != "127.0.0.1" || u.Port() == "" ||
		u.User != nil || u.Path != "" || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return u.String()
}

func registerConfiguredHTTPClient(mux *http.ServeMux) {
	registerHTTPClientDemo(mux, os.Getenv("VEREDA_HTTP_FIXTURE"), os.Getenv("VEREDA_TLS_FIXTURE"), time.Second)
}
