// Package app compõe serviços, eventos e rotas durante a inicialização.
package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/gabrielsouto/vereda/container"
	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/web"
)

const (
	Bootstrap = "App.bootstrap" // Serviços disponíveis, antes das rotas.
	Ready     = "App.ready"     // Depois do registro de todas as rotas.
)

var (
	ErrDuplicatePlugin = errors.New("app: plugin duplicado")
	ErrAlreadyStarted  = errors.New("app: inicialização já solicitada")
	ErrStartupStopped  = errors.New("app: inicialização interrompida pelo evento")
)

// Plugin declara os pontos de registro de um módulo.
type Plugin struct {
	Name     string
	Services func(*container.Registry) error
	Events   func(*event.Bus[*Application]) error
	Routes   func(context.Context, *web.Router, *Application) error
}

// Builder é uma composição para uma única tentativa de inicialização.
// Crie outro Builder para iniciar outra aplicação, inclusive depois de uma falha.
type Builder struct {
	plugins []Plugin
	started atomic.Bool
}

func New(plugins ...Plugin) *Builder {
	return &Builder{plugins: slices.Clone(plugins)}
}

// Application atende HTTP e expõe os serviços e os eventos do mesmo processo.
type Application struct {
	Services *container.Container
	Events   *event.Bus[*Application]
	mux      *http.ServeMux
}

func (a *Application) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mux.ServeHTTP(w, r)
}

// Start verifica os plugins, registra serviços e listeners, dispara Bootstrap,
// registra as rotas e dispara Ready. Uma falha impede a publicação da aplicação.
// O contexto também acompanha as fábricas Shared durante a vida da aplicação.
func (b *Builder) Start(ctx context.Context) (*Application, error) {
	if !b.started.CompareAndSwap(false, true) {
		return nil, ErrAlreadyStarted
	}
	names := make(map[string]bool, len(b.plugins))
	for _, plugin := range b.plugins {
		name := strings.TrimSpace(plugin.Name)
		if name == "" || name != plugin.Name {
			return nil, fmt.Errorf("app: nome de plugin inválido %q", plugin.Name)
		}
		if names[name] {
			return nil, fmt.Errorf("%w: %q", ErrDuplicatePlugin, name)
		}
		names[name] = true
	}

	registry := &container.Registry{}
	application := &Application{Events: &event.Bus[*Application]{}, mux: http.NewServeMux()}
	for _, plugin := range b.plugins {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if plugin.Services != nil {
			if err := plugin.Services(registry); err != nil {
				return nil, fmt.Errorf("app: serviços de %q: %w", plugin.Name, err)
			}
		}
		if plugin.Events != nil {
			if err := plugin.Events(application.Events); err != nil {
				return nil, fmt.Errorf("app: eventos de %q: %w", plugin.Name, err)
			}
		}
	}
	var err error
	application.Services, err = registry.Build(ctx)
	if err != nil {
		return nil, err
	}
	if err := application.dispatch(ctx, Bootstrap); err != nil {
		return nil, err
	}
	router := web.NewRouter(application.mux)
	for _, plugin := range b.plugins {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if plugin.Routes != nil {
			if err := plugin.Routes(ctx, router, application); err != nil {
				return nil, fmt.Errorf("app: rotas de %q: %w", plugin.Name, err)
			}
		}
	}
	if err := application.dispatch(ctx, Ready); err != nil {
		return nil, err
	}
	return application, nil
}

func (a *Application) dispatch(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	stopped, err := a.Events.Dispatch(ctx, name, a)
	if err != nil {
		return fmt.Errorf("app: evento %q: %w", name, err)
	}
	if stopped {
		return fmt.Errorf("%w: %q", ErrStartupStopped, name)
	}
	return ctx.Err()
}
