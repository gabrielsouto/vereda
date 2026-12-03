package web

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/gabrielsouto/vereda/view"
)

var ErrUnauthorized = errors.New("autenticação necessária")

// AuthState distingue uma estratégia ausente de credenciais rejeitadas.
type AuthState uint8

const (
	NoCredentials AuthState = iota
	Authenticated
	Rejected
)

// Strategy extrai e resolve credenciais de uma requisição.
type Strategy[I any] struct {
	Name    string
	Resolve func(*http.Request) (I, AuthState, error)
}

// Identifier resolve credenciais tipadas e distingue recusa de falha operacional.
type Identifier[C, I any] func(context.Context, C) (I, bool, error)

type BasicCredentials struct {
	Username string
	Password string
}

func Basic[I any](identify Identifier[BasicCredentials, I]) Strategy[I] {
	return Strategy[I]{Name: "basic", Resolve: func(r *http.Request) (I, AuthState, error) {
		var zero I
		headers := r.Header.Values("Authorization")
		if len(headers) == 0 {
			return zero, NoCredentials, nil
		}
		username, password, ok := r.BasicAuth()
		if len(headers) != 1 || !ok || username == "" || password == "" {
			return zero, Rejected, nil
		}
		identity, found, err := identify(r.Context(), BasicCredentials{Username: username, Password: password})
		if err != nil || !found {
			return zero, Rejected, err
		}
		return identity, Authenticated, nil
	}}
}

type authMethodKey struct{}

// AuthenticationMethod informa qual estratégia instalou a identidade.
func AuthenticationMethod(ctx context.Context) string {
	method, _ := ctx.Value(authMethodKey{}).(string)
	return method
}

// Authenticate combina estratégias em ordem. Credenciais ausentes permitem
// avançar. Uma recusa encerra a busca, preservando a precedência declarada.
func Authenticate[I any](label func(I) string, strategies ...Strategy[I]) Middleware {
	strategies = slices.Clone(strategies)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Context().Value(identityKey{}) != nil {
				ctx := context.WithValue(r.Context(), identityKey{}, nil)
				ctx = context.WithValue(ctx, authMethodKey{}, "")
				r = r.WithContext(view.WithIdentity(ctx, ""))
			}
			for _, strategy := range strategies {
				identity, state, err := strategy.Resolve(r)
				if err != nil {
					reportHTTPError(w, http.StatusInternalServerError, err)
					http.Error(w, "Erro interno", http.StatusInternalServerError)
					return
				}
				if state == NoCredentials {
					continue
				}
				if state == Authenticated {
					ctx := context.WithValue(r.Context(), identityKey{}, identity)
					ctx = context.WithValue(ctx, authMethodKey{}, strategy.Name)
					if label != nil {
						ctx = view.WithIdentity(ctx, label(identity))
					}
					r = r.WithContext(ctx)
				}
				break
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAPI responde 401 em JSON quando a requisição não tem identidade.
func RequireAPI[I any](challenge string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			if _, ok := Identity[I](r.Context()); !ok {
				if challenge != "" {
					w.Header().Set("WWW-Authenticate", challenge)
				}
				ReplyJSON(w, http.StatusUnauthorized, nil, ErrUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
