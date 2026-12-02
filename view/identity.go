package view

import "context"

type identityLabel struct{}

// WithIdentity guarda o texto da identidade logada para o layout, como o
// $this->Identity->get('email') do IdentityHelper do Cake.
func WithIdentity(ctx context.Context, label string) context.Context {
	return context.WithValue(ctx, identityLabel{}, label)
}

func identityFrom(ctx context.Context) string {
	s, _ := ctx.Value(identityLabel{}).(string)
	return s
}
