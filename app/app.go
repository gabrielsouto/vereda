// Package app compõe serviços, eventos e rotas durante a inicialização.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/container"
	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/seed"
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

var pluginSegment = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(?:-[A-Za-z0-9]+)*$`)

// Plugin declara os pontos de registro de um módulo.
type Plugin struct {
	Name         string
	// Module optionally identifies the Go module for versioned discovery.
	Module       string
	Requires     []string
	Services     func(*container.Registry) error
	Bootstrap    func(context.Context, *Application) error
	Middleware   func(http.Handler) http.Handler
	Events       func(*event.Bus[*Application]) error
	Routes       func(context.Context, *web.Router, *Application) error
	ScopedRoutes func(context.Context, web.RouteScope, *Application) error
	Commands     []console.Command
	Assets       fs.FS
	// AssetDirectory é a origem local opcional para publicar por link.
	AssetDirectory string
	Templates      fs.FS
	// Migrations e Seeds são as migrations e os seeds do plugin, usados por
	// "migrations migrate --plugin" e "seeds run --plugin".
	Migrations func(migrate.Dialect) ([]migrate.Migration, error)
	Seeds      []seed.Seed
}

// Builder é uma composição para uma única tentativa de inicialização.
// Crie outro Builder para iniciar outra aplicação, inclusive depois de uma falha.
type Builder struct {
	plugins []Plugin
	started atomic.Bool
}

func New(plugins ...Plugin) *Builder {
	plugins = slices.Clone(plugins)
	for i := range plugins {
		plugins[i].Requires = slices.Clone(plugins[i].Requires)
	}
	return &Builder{plugins: plugins}
}

// Application atende HTTP e expõe os serviços e os eventos do mesmo processo.
type Application struct {
	Services *container.Container
	Events   *event.Bus[*Application]
	mux      *http.ServeMux
	handler  http.Handler
	plugins  []string
}

func (a *Application) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.handler == nil { a.mux.ServeHTTP(w,r); return }
	a.handler.ServeHTTP(w, r)
}

// ServeMux permite inspecionar as rotas da aplicação e dos plugins no console.
// Conclua todos os registros em StartWithRoutes, antes de atender requisições.
func (a *Application) ServeMux() *http.ServeMux { return a.mux }

// Plugins retorna os nomes carregados em ordem de dependência.
func (a *Application) Plugins() []string { return slices.Clone(a.plugins) }

// Start verifica os plugins, registra serviços e listeners, dispara Bootstrap,
// registra as rotas e dispara Ready. Uma falha impede a publicação da aplicação.
// O contexto também acompanha as fábricas Shared durante a vida da aplicação.
func (b *Builder) Start(ctx context.Context) (*Application, error) {
	return b.StartWithRoutes(ctx, nil)
}

// StartupPanic contains private diagnostics for the application's logger.
// Error intentionally omits the panic value and stack.
type StartupPanic struct {
	Value any
	Stack []byte
}
func(e *StartupPanic) Error()string{return "app: falha interna durante a inicialização"}

// StartWithRoutes registra as rotas da aplicação no mesmo router dos plugins.
func (b *Builder) StartWithRoutes(ctx context.Context, routes func(*web.Router)) (application *Application, err error) {
	if !b.started.CompareAndSwap(false, true) {
		return nil, ErrAlreadyStarted
	}
	defer func(){
		if value:=recover();value!=nil{
			application=nil
			err=&StartupPanic{Value:value,Stack:debug.Stack()}
		}
	}()
	plugins, err := orderPlugins(b.plugins)
	if err != nil {
		return nil, err
	}
	registry := &container.Registry{}
	application = &Application{Events: &event.Bus[*Application]{}, mux: http.NewServeMux()}
	for _, plugin := range plugins {
		application.plugins = append(application.plugins, plugin.Name)
	}
	for _, plugin := range plugins {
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
	application.Services, err = registry.Build(ctx)
	if err != nil {
		return nil, err
	}
	for _, plugin := range plugins {
		if err:=ctx.Err();err!=nil{return nil,err}
		if plugin.Bootstrap!=nil {
			if err:=plugin.Bootstrap(ctx,application);err!=nil{return nil,fmt.Errorf("app: bootstrap de %q: %w",plugin.Name,err)}
		}
	}
	if err := application.dispatch(ctx, Bootstrap); err != nil {
		return nil, err
	}
	router := web.NewRouter(application.mux)
	if routes != nil {
		routes(router)
	}
	for _, plugin := range plugins {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if plugin.Routes != nil {
			if err := plugin.Routes(ctx, router, application); err != nil {
				return nil, fmt.Errorf("app: rotas de %q: %w", plugin.Name, err)
			}
		}
		if plugin.ScopedRoutes != nil {
			if err := plugin.ScopedRoutes(ctx, router.Prefix(plugin.Name), application); err != nil {
				return nil, fmt.Errorf("app: rotas de %q: %w", plugin.Name, err)
			}
		}
		if plugin.Assets != nil {
			router.Scope("/plugins/"+strings.ToLower(plugin.Name), "").Handle("", "GET /{file...}", pluginAssets(plugin.Assets))
		}
	}
	application.handler=application.mux
	for i:=len(plugins)-1;i>=0;i--{
		if plugins[i].Middleware!=nil{
			application.handler=plugins[i].Middleware(application.handler)
			if application.handler==nil{return nil,fmt.Errorf("app: middleware nulo de %q",plugins[i].Name)}
		}
	}
	if err := application.dispatch(ctx, Ready); err != nil {
		return nil, err
	}
	return application, nil
}

func orderPlugins(plugins []Plugin) ([]Plugin, error) {
	names := make(map[string]Plugin, len(plugins))
	prefixes := make(map[string]string)
	for _, plugin := range plugins {
		name := strings.TrimSpace(plugin.Name)
		if name == "" || name != plugin.Name {
			return nil, fmt.Errorf("app: nome de plugin inválido %q", plugin.Name)
		}
		if _, exists := names[name]; exists {
			return nil, fmt.Errorf("%w: %q", ErrDuplicatePlugin, name)
		}
		names[name] = plugin
		if plugin.ScopedRoutes != nil || plugin.Assets != nil {
			if !pluginSegment.MatchString(name) {
				return nil, fmt.Errorf("app: plugin %q exige nome com letras, números ou hífen para montar rotas", name)
			}
			prefix := strings.ToLower(name)
			if previous, exists := prefixes[prefix]; exists {
				return nil, fmt.Errorf("app: plugins %q e %q usam o mesmo escopo", previous, name)
			}
			prefixes[prefix] = name
		}
	}

	var ordered []Plugin
	added, active := make(map[string]bool), make(map[string]bool)
	var visit func(Plugin) error
	visit = func(plugin Plugin) error {
		if active[plugin.Name] {
			return fmt.Errorf("app: ciclo de dependências no plugin %q", plugin.Name)
		}
		if added[plugin.Name] {
			return nil
		}
		active[plugin.Name] = true
		for _, name := range plugin.Requires {
			dependency, exists := names[name]
			if !exists {
				return fmt.Errorf("app: plugin %q requer %q", plugin.Name, name)
			}
			if err := visit(dependency); err != nil {
				return err
			}
		}
		delete(active, plugin.Name)
		added[plugin.Name] = true
		ordered = append(ordered, plugin)
		return nil
	}
	for _, plugin := range plugins {
		if err := visit(plugin); err != nil {
			return nil, err
		}
	}
	return ordered, nil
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
