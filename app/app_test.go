package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"testing/fstest"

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

func TestDependenciasEEscopoDePlugins(t *testing.T) {
	expected := struct {
		Plugins []string `json:"plugins"`
		Path    string   `json:"path"`
		Asset   struct {
			Status  int    `json:"status"`
			Body    string `json:"body"`
			Missing int    `json:"missing"`
		} `json:"asset"`
	}{Plugins: []string{"Core", "Reports"}, Path: "/reports/summary"}
	expected.Asset.Status, expected.Asset.Body, expected.Asset.Missing = 200, "body { color: blue; }", 404
	if fixture := os.Getenv("VEREDA_CAKE_PLUGIN_FIXTURE"); fixture != "" {
		data, err := os.ReadFile(fixture)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &expected); err != nil {
			t.Fatal(err)
		}
	}
	base := Plugin{Name: "Core"}
	reports := Plugin{Name: "Reports", Requires: []string{"Core"},
		Assets: fstest.MapFS{"fixture.css": {Data: []byte("body { color: blue; }")}},
		ScopedRoutes: func(_ context.Context, scope web.RouteScope, a *Application) error {
			scope.Handle("summary", "GET /summary", web.JSON(func(*http.Request) ([]string, error) {
				return a.Plugins(), nil
			}))
			return nil
		},
	}
	builder := New(reports, base)
	reports.Requires[0] = "mudança depois do registro"
	app, err := builder.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, expected.Path, nil))
	var loaded []string
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &loaded) != nil || !reflect.DeepEqual(loaded, expected.Plugins) {
		t.Fatalf("escopo e ordem: HTTP %d, %s", response.Code, response.Body)
	}
	response = httptest.NewRecorder()
	app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/summary", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("rota fora do escopo: HTTP %d", response.Code)
	}
	response = httptest.NewRecorder()
	app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/plugins/reports/fixture.css", nil))
	if response.Code != expected.Asset.Status || response.Body.String() != expected.Asset.Body {
		t.Fatalf("asset: HTTP %d, %s", response.Code, response.Body)
	}
	response = httptest.NewRecorder()
	app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/plugins/reports/missing.css", nil))
	if response.Code != expected.Asset.Missing {
		t.Fatalf("asset ausente: HTTP %d", response.Code)
	}
	reports.Requires = []string{"Core"}
	if _, err := New(reports).Start(t.Context()); err == nil {
		t.Fatal("dependência ausente foi aceita")
	}
	base.Requires = []string{"Reports"}
	if _, err := New(reports, base).Start(t.Context()); err == nil {
		t.Fatal("dependência circular foi aceita")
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
