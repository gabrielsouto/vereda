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
