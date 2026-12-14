// Package httpclient compõe net/http com cabeçalhos padrão e retry explícito.
package httpclient

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"
)

type Options struct {
	// Timeout vale por tentativa, inclusive durante a leitura do corpo.
	// Use o contexto da requisição para limitar a operação inteira.
	Timeout       time.Duration
	Transport     http.RoundTripper
	Headers       http.Header
	Jar           http.CookieJar
	CheckRedirect func(*http.Request, []*http.Request) error
	Retry         Retry
}

type Retry struct {
	// MaxAttempts inclui a primeira tentativa. Zero e um desativam retry.
	MaxAttempts int
	Delay       time.Duration
	// ShouldRetry deve considerar o método, a idempotência e o resultado.
	ShouldRetry func(method string, status int, err error) bool
}

type Client struct {
	client  http.Client
	headers http.Header
	retry   Retry
}

func New(options Options) *Client {
	headers := make(http.Header, len(options.Headers))
	for key, values := range options.Headers {
		headers[http.CanonicalHeaderKey(key)] = slices.Clone(values)
	}
	return &Client{
		client: http.Client{
			Timeout: options.Timeout, Transport: options.Transport, CheckRedirect: options.CheckRedirect, Jar: options.Jar,
		},
		headers: headers, retry: options.Retry,
	}
}

type Result struct {
	// Response segue o contrato de net/http. O chamador fecha o corpo.
	Response *http.Response
	Attempts int
}

// Do executa a requisição. O retry respeita o contexto e usa GetBody para
// reproduzir corpos quando a política autorizou a próxima tentativa.
// Attempts conta chamadas ao cliente, sem contar o seguimento de redirects.
func (c *Client) Do(req *http.Request) (Result, error) {
	if req == nil {
		return Result{}, errors.New("httpclient: requisição ausente")
	}
	ctx := req.Context()
	var result Result
	for ctx.Err() == nil {
		attempt := req.Clone(ctx)
		if attempt.Header == nil {
			attempt.Header = make(http.Header)
		}
		for key, values := range c.headers {
			if _, exists := attempt.Header[key]; !exists {
				attempt.Header[key] = slices.Clone(values)
			}
		}
		if result.Attempts > 0 && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return result, err
			}
			attempt.Body = body
		}
		response, err := c.client.Do(attempt)
		result = Result{Response: response, Attempts: result.Attempts + 1}
		if !c.shouldRetry(req, result, err) {
			return result, err
		}
		if response != nil {
			if err == nil {
				response.Body.Close()
			}
			result.Response = nil
		}
		if err := wait(ctx, c.retry.Delay); err != nil {
			return result, err
		}
	}
	if result.Attempts == 0 && req.Body != nil {
		req.Body.Close()
	}
	return result, ctx.Err()
}

func (c *Client) shouldRetry(req *http.Request, result Result, err error) bool {
	if req.Context().Err() != nil || result.Attempts >= c.retry.MaxAttempts || c.retry.ShouldRetry == nil {
		return false
	}
	if req.Body != nil && req.Body != http.NoBody && req.GetBody == nil {
		return false
	}
	status := 0
	if result.Response != nil {
		status = result.Response.StatusCode
	}
	return c.retry.ShouldRetry(req.Method, status, err)
}

func wait(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
