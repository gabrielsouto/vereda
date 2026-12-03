package web

import "context"

// Policy decide se a identidade da requisição pode agir sobre um recurso.
type Policy[I, R any] func(context.Context, I, R) bool

// Authorize resolve a identidade instalada por Auth e aplica a política.
func (p Policy[I, R]) Authorize(ctx context.Context, resource R) error {
	identity, ok := Identity[I](ctx)
	if !ok || p == nil || !p(ctx, identity, resource) {
		return ErrForbidden
	}
	return nil
}

// ScopedPolicy reúne a decisão por recurso e a restrição de consultas.
type ScopedPolicy[I, R, Q any] struct {
	Policy[I, R]
	Scope func(context.Context, I, Q) Q
}

// ApplyScope restringe a consulta antes da execução.
func (p ScopedPolicy[I, R, Q]) ApplyScope(ctx context.Context, query Q) (Q, error) {
	identity, ok := Identity[I](ctx)
	if !ok || p.Scope == nil {
		var zero Q
		return zero, ErrForbidden
	}
	return p.Scope(ctx, identity, query), nil
}
