package container

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestScopesEAliases(t *testing.T) {
	type instance struct{ name string }
	type contextKey struct{}
	const shared Key[*instance] = "shared"
	const scoped Key[*instance] = "request"
	const alias Key[*instance] = "request-alias"
	var registry Registry
	var sharedCalls, scopedCalls atomic.Int64
	reading := func(calls *atomic.Int64) Factory[*instance] {
		return func(ctx context.Context) (*instance, error) {
			calls.Add(1)
			return &instance{name: ctx.Value(contextKey{}).(string)}, nil
		}
	}
	must(t, Register(&registry, shared, Shared, reading(&sharedCalls)))
	must(t, Register(&registry, scoped, PerRequest, reading(&scopedCalls)))
	must(t, Alias(&registry, alias, scoped))
	app, err := registry.Build(context.WithValue(t.Context(), contextKey{}, "app"))
	must(t, err)
	first := app.Scope(context.WithValue(t.Context(), contextKey{}, "primeira"))
	second := app.Scope(context.WithValue(t.Context(), contextKey{}, "segunda"))
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			a, err := Resolve(first, shared)
			if err != nil || a.name != "app" {
				t.Errorf("instância compartilhada = %v, %v", a, err)
			}
			b, err := Resolve(first, alias)
			if err != nil || b.name != "primeira" {
				t.Errorf("instância da primeira requisição = %v, %v", b, err)
			}
		})
	}
	wg.Wait()
	a, err := Resolve(first, shared)
	must(t, err)
	b, err := Resolve(second, shared)
	must(t, err)
	if a != b || sharedCalls.Load() != 1 {
		t.Fatalf("fábrica compartilhada executou %d vezes", sharedCalls.Load())
	}
	x, err := Resolve(first, scoped)
	must(t, err)
	xAlias, err := Resolve(first, alias)
	must(t, err)
	y, err := Resolve(second, scoped)
	must(t, err)
	if x != xAlias || x == y || y.name != "segunda" || scopedCalls.Load() != 2 {
		t.Fatalf("escopos da requisição = %v, %v, %v, total de fábricas %d", x, xAlias, y, scopedCalls.Load())
	}
}

func TestRegistrySubstituiSemModificarAplicacaoAnterior(t *testing.T) {
	const value Key[string] = "original"
	const alias Key[string] = "alias"
	var registry Registry
	must(t, Instance(&registry, value, "primeira"))
	must(t, Alias(&registry, alias, value))
	first, err := registry.Build(t.Context())
	must(t, err)
	must(t, Replace(&registry, value, Shared, func(context.Context) (string, error) { return "segunda", nil }))
	second, err := registry.Build(t.Context())
	must(t, err)
	for app, want := range map[*Container]string{first: "primeira", second: "segunda"} {
		got, err := Resolve(app.Scope(t.Context()), alias)
		if err != nil || got != want {
			t.Fatalf("alias = %q, esperava %q, %v", got, want, err)
		}
	}
	if _, err := Resolve(first.Scope(t.Context()), Key[int](value)); !errors.Is(err, ErrType) {
		t.Fatalf("consulta com tipo divergente = %v", err)
	}
	if err := Instance(&registry, value, "duplicado"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("registro duplicado = %v", err)
	}
}

func TestRegistryDetectaAliasesInvalidosEFalhaDaFabrica(t *testing.T) {
	const a Key[string] = "a"
	const b Key[string] = "b"
	var registry Registry
	must(t, Alias(&registry, a, b))
	if _, err := registry.Build(t.Context()); !errors.Is(err, ErrMissing) {
		t.Fatalf("alias sem destino = %v", err)
	}
	must(t, Alias(&registry, b, a))
	if _, err := registry.Build(t.Context()); !errors.Is(err, ErrAliasCycle) {
		t.Fatalf("ciclo de aliases = %v", err)
	}
	boom := errors.New("erro de fábrica")
	calls := 0
	var faulty Registry
	must(t, Register(&faulty, a, PerRequest, func(context.Context) (string, error) {
		calls++
		return "", boom
	}))
	app, err := faulty.Build(t.Context())
	must(t, err)
	scope := app.Scope(t.Context())
	for range 2 {
		if _, err := Resolve(scope, a); !errors.Is(err, boom) {
			t.Fatalf("erro da fábrica = %v", err)
		}
	}
	if calls != 1 {
		t.Fatalf("a fábrica com erro executou %d vezes no mesmo escopo", calls)
	}
}
