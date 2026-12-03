package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gabrielsouto/vereda/container"
	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/web"
)

func TestPluginComServicoRotaEEventos(t *testing.T) {
	const key container.Key[string] = "label"
	var phases []string
	plugin := Plugin{Name: "sample",
		Services: func(r *container.Registry) error {
			phases = append(phases, "services")
			return container.Instance(r, key, "catálogo")
		},
		Events: func(bus *event.Bus[*Application]) error {
			bus.On(Bootstrap, 0, func(ctx context.Context, e *event.Event[*Application]) error {
				phases = append(phases, "bootstrap")
				_, err := container.Resolve(e.Data.Services.Scope(ctx), key)
				return err
			})
			bus.On(Ready, 0, func(_ context.Context, e *event.Event[*Application]) error {
				phases = append(phases, "ready")
				return nil
			})
			return nil
		},
		Routes: func(ctx context.Context, r *web.Router, a *Application) error {
			phases = append(phases, "routes")
			label, err := container.Resolve(a.Services.Scope(ctx), key)
			if err != nil {
				return err
			}
			r.Handle("sample:index", "GET /sample", web.JSON(func(*http.Request) (string, error) { return label, nil }))
			return nil
		},
	}
	builder := New(plugin)
	a, err := builder.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/sample", nil))
	if w.Code != 200 || w.Body.String() != `"catálogo"` {
		t.Fatalf("plugin respondeu HTTP %d: %s", w.Code, w.Body)
	}
	if !reflect.DeepEqual(phases, []string{"services", "bootstrap", "routes", "ready"}) {
		t.Fatalf("ordem de inicialização = %v", phases)
	}
	if _, err := builder.Start(t.Context()); !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("segunda inicialização = %v", err)
	}
}

func TestInicializacaoDuplicadaOuFalhaNaoPublicaAplicacao(t *testing.T) {
	duplicate := Plugin{Name: "duplicado", Services: func(*container.Registry) error {
		t.Fatal("executou registro apesar da duplicata")
		return nil
	}}
	if a, err := New(duplicate, duplicate).Start(t.Context()); a != nil || !errors.Is(err, ErrDuplicatePlugin) {
		t.Fatalf("plugins duplicados = %v, %v", a, err)
	}
	probeErr := errors.New("serviço indisponível")
	routesCalled := false
	plugin := Plugin{Name: "failure",
		Events: func(bus *event.Bus[*Application]) error {
			bus.On(Bootstrap, 0, func(context.Context, *event.Event[*Application]) error { return probeErr })
			return nil
		},
		Routes: func(context.Context, *web.Router, *Application) error {
			routesCalled = true
			return nil
		},
	}
	builder := New(plugin)
	if a, err := builder.Start(t.Context()); a != nil || !errors.Is(err, probeErr) || routesCalled {
		t.Fatalf("falha de bootstrap = %v, %v, rotas %t", a, err, routesCalled)
	}
	if _, err := builder.Start(t.Context()); !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("segunda inicialização após falha = %v", err)
	}
	plugin.Events = func(bus *event.Bus[*Application]) error {
		bus.On(Ready, 0, func(_ context.Context, e *event.Event[*Application]) error {
			e.Stop()
			return nil
		})
		return nil
	}
	if a, err := New(plugin).Start(t.Context()); a != nil || !errors.Is(err, ErrStartupStopped) || !routesCalled {
		t.Fatalf("interrupção em Ready = %v, %v, rotas %t", a, err, routesCalled)
	}
}

func TestStartConcorrenteExecutaRegistroUmaVez(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	builder := New(Plugin{Name: "shared", Services: func(*container.Registry) error {
		close(entered)
		<-release
		return nil
	}})
	go func() {
		_, err := builder.Start(t.Context())
		done <- err
	}()
	<-entered
	a, err := builder.Start(t.Context())
	close(release)
	if a != nil || !errors.Is(err, ErrAlreadyStarted) {
		t.Errorf("inicialização concorrente = %v, %v", a, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
