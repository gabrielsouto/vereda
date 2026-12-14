// Package container registra dependências tipadas e suas instâncias por escopo.
package container

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
)

type Key[T any] string

type Lifetime uint8

const (
	// Shared pertence à aplicação construída pelo Registry.
	Shared Lifetime = iota
	// PerRequest pertence a um Scope, normalmente criado para uma requisição.
	PerRequest
	// Transient cria uma instância a cada resolução.
	Transient
)

var (
	ErrDuplicate  = errors.New("container: registro duplicado")
	ErrMissing    = errors.New("container: registro inexistente")
	ErrType       = errors.New("container: tipo incompatível")
	ErrAliasCycle = errors.New("container: ciclo entre aliases")
)

type Factory[T any] func(context.Context) (T, error)

type definition struct {
	typ      reflect.Type
	lifetime Lifetime
	build    func(context.Context) (any, error)
	alias    string
	tags []string
}

// Registry é a configuração editável no bootstrap e nos testes. O valor zero
// pode ser usado diretamente. Cada Build usa uma cópia dessas definições.
type Registry struct{ definitions map[string]definition }

type boxed[T any] struct{ value T }

func define[T any](lifetime Lifetime, factory Factory[T]) (definition, error) {
	if (lifetime != Shared && lifetime != PerRequest && lifetime != Transient) || factory == nil {
		return definition{}, errors.New("container: informe um escopo e uma fábrica válidos")
	}
	return definition{typ: reflect.TypeFor[T](), lifetime: lifetime, build: func(ctx context.Context) (any, error) {
		value, err := factory(ctx)
		return boxed[T]{value}, err
	}}, nil
}

func Register[T any](r *Registry, key Key[T], lifetime Lifetime, factory Factory[T]) error {
	entry, err := define(lifetime, factory)
	if err != nil {
		return err
	}
	return r.add(string(key), entry)
}

// Instance registra um valor que já foi construído pela aplicação.
func Instance[T any](r *Registry, key Key[T], value T) error {
	return Register(r, key, Shared, func(context.Context) (T, error) { return value, nil })
}

// Alias adiciona outro nome para a mesma definição e o mesmo cache de instâncias.
func Alias[T any](r *Registry, alias, target Key[T]) error {
	if strings.TrimSpace(string(target)) == "" {
		return errors.New("container: destino do alias vazio")
	}
	return r.add(string(alias), definition{typ: reflect.TypeFor[T](), alias: string(target)})
}

// Replace troca a definição de uma chave principal antes de Build. Os aliases
// continuam apontando para ela e os containers anteriores ficam independentes.
func Replace[T any](r *Registry, key Key[T], lifetime Lifetime, factory Factory[T]) error {
	old, ok := r.definitions[string(key)]
	if !ok {
		return fmt.Errorf("%w: %q", ErrMissing, key)
	}
	if old.typ != reflect.TypeFor[T]() {
		return fmt.Errorf("%w: %q", ErrType, key)
	}
	if old.alias != "" {
		return fmt.Errorf("container: substitua o destino principal de %q", key)
	}
	entry, err := define(lifetime, factory)
	if err != nil {
		return err
	}
	entry.tags = slices.Clone(old.tags)
	r.definitions[string(key)] = entry
	return nil
}

func (r *Registry) add(name string, entry definition) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("container: chave vazia")
	}
	if _, exists := r.definitions[name]; exists {
		return fmt.Errorf("%w: %q", ErrDuplicate, name)
	}
	if r.definitions == nil {
		r.definitions = make(map[string]definition)
	}
	r.definitions[name] = entry
	return nil
}

type provider struct {
	definition
	shared func() (any, error)
}

// Container armazena as definições resolvidas e as instâncias da aplicação.
type Container struct{
 providers map[string]*provider
 tags map[string][]string
}

// Build verifica os aliases. Fábricas Shared recebem o contexto da aplicação
// informado aqui. Cada fábrica executa uma vez por escopo, mesmo se falhar.
func (r *Registry) Build(ctx context.Context) (*Container, error) {
	built := &Container{providers: make(map[string]*provider, len(r.definitions)), tags: make(map[string][]string)}
	visiting := make(map[string]bool)
	var resolve func(string) (*provider, error)
	resolve = func(name string) (*provider, error) {
		if p := built.providers[name]; p != nil {
			return p, nil
		}
		if visiting[name] {
			return nil, fmt.Errorf("%w: %q", ErrAliasCycle, name)
		}
		entry, ok := r.definitions[name]
		if !ok {
			return nil, fmt.Errorf("%w: %q", ErrMissing, name)
		}
		p := &provider{definition: entry}
		if entry.alias != "" {
			visiting[name] = true
			var err error
			p, err = resolve(entry.alias)
			delete(visiting, name)
			if err != nil {
				return nil, fmt.Errorf("alias %q: %w", name, err)
			}
			if entry.typ != p.typ {
				return nil, fmt.Errorf("%w: alias %q", ErrType, name)
			}
		} else if p.lifetime == Shared {
			p.shared = sync.OnceValues(func() (any, error) { return entry.build(ctx) })
		}
		built.providers[name] = p
		return p, nil
	}
	for _, name := range slices.Sorted(maps.Keys(r.definitions)) {
		if _, err := resolve(name); err != nil {
			return nil, err
		}
		for _,tag := range r.definitions[name].tags { built.tags[tag]=append(built.tags[tag],name) }
	}
	return built, nil
}

// Scope guarda as instâncias de uma requisição e o contexto de suas fábricas.
type Scope struct {
	app   *Container
	ctx   context.Context
	mu    sync.Mutex
	local map[*provider]func() (any, error)
}

func (c *Container) Scope(ctx context.Context) *Scope { return &Scope{app: c, ctx: ctx} }

func Resolve[T any](scope *Scope, key Key[T]) (T, error) {
	var zero T
	if scope == nil || scope.app == nil {
		return zero, errors.New("container: resolução exige um escopo")
	}
	p := scope.app.providers[string(key)]
	if p == nil {
		return zero, fmt.Errorf("%w: %q", ErrMissing, key)
	}
	if p.typ != reflect.TypeFor[T]() {
		return zero, fmt.Errorf("%w: %q", ErrType, key)
	}
	get := p.shared
	switch p.lifetime {
	case PerRequest: get = scope.instance(p)
	case Transient: get = func()(any,error){return p.build(scope.ctx)}
	}
	value, err := get()
	if err != nil {
		return zero, fmt.Errorf("container: fábrica de %q: %w", key, err)
	}
	return value.(boxed[T]).value, nil
}

func (s *Scope) instance(p *provider) func() (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if get := s.local[p]; get != nil {
		return get
	}
	get := sync.OnceValues(func() (any, error) { return p.build(s.ctx) })
	if s.local == nil {
		s.local = make(map[*provider]func() (any, error))
	}
	s.local[p] = get
	return get
}
