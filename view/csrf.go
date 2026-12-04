package view

import (
	"context"
	"html/template"
)

type csrfKey struct{}
type formTokenKey struct{}
type namedFormTokensKey struct{}

// WithCSRF disponibiliza o token da requisição aos templates.
func WithCSRF(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, csrfKey{}, token)
}

// CSRFToken devolve o token disponibilizado por WithCSRF.
func CSRFToken(ctx context.Context) string {
	token, _ := ctx.Value(csrfKey{}).(string)
	return token
}

// WithFormToken disponibiliza a assinatura de integridade do formulário.
func WithFormToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, formTokenKey{}, token)
}

// WithNamedFormTokens disponibiliza assinaturas de formulários na mesma página.
func WithNamedFormTokens(ctx context.Context, tokens map[string]string) context.Context {
	return context.WithValue(ctx, namedFormTokensKey{}, tokens)
}

func hiddenToken(name, token string) template.HTML {
	if token == "" {
		return ""
	}
	return template.HTML(`<div hidden="hidden"><input type="hidden" name="` + esc(name) + `" value="` + esc(token) + `"></div>`)
}
