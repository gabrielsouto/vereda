package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/event"
)

func TestCheckHTTPCachePulaPresenterEExecutaAfterFilter(t *testing.T) {
	modified := time.Date(2025, time.July, 9, 12, 0, 0, 0, time.UTC)
	validator := CacheValidators{ETag: `"rev,2"`, LastModified: modified}
	date := modified.Format(http.TimeFormat)
	old := modified.Add(-time.Second).Format(http.TimeFormat)
	for _, tc := range []struct {
		name, method string
		tags         []string
		date         string
		want         int
	}{
		{"primeira visita", "GET", nil, "", 200},
		{"tag fraca com vírgula e campos repetidos", "GET", []string{`"outra"`, `W/"rev,2"`}, "", 304},
		{"tag inválida", "GET", []string{`"rev,2"extra`}, date, 200},
		{"tag curinga", "GET", []string{"*"}, "", 304},
		{"data", "GET", nil, date, 304},
		{"data inválida", "GET", nil, "inválida", 200},
		{"tag prevalece sobre data antiga", "GET", []string{`"rev,2"`}, old, 304},
		{"tag divergente prevalece sobre data igual", "GET", []string{`"antiga"`}, date, 200},
		{"HEAD", "HEAD", []string{`"rev,2"`}, "", 304},
		{"POST", "POST", []string{`"rev,2"`}, "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var trace []string
			record := func(name string) event.Listener[*ControllerRequest] {
				return func(context.Context, *event.Event[*ControllerRequest]) error {
					trace = append(trace, name)
					return nil
				}
			}
			lifecycle := NewController(Component{
				BeforeFilter: record("beforeFilter"), Startup: record("startup"), BeforeRender: record("beforeRender"),
				AfterFilter: record("afterFilter"),
			}, CheckHTTPCache(), Component{BeforeRender: record("lateRender")})
			action := lifecycle.Handle(func(current *ControllerRequest) (Presenter, error) {
				trace = append(trace, "action")
				validator.Apply(current.Response.Header)
				current.Response.Header.Set("Content-Type", "text/plain")
				return func(c *ControllerRequest) error {
					trace = append(trace, "present")
					c.Response.Body = []byte("conteúdo")
					return nil
				}, nil
			})
			r := httptest.NewRequest(tc.method, "/", nil)
			for _, tag := range tc.tags {
				r.Header.Add("If-None-Match", tag)
			}
			if tc.date != "" {
				r.Header.Set("If-Modified-Since", tc.date)
			}
			w := httptest.NewRecorder()
			action.ServeHTTP(w, r)
			wantTrace := []string{"beforeFilter", "startup", "action", "beforeRender"}
			wantBody := ""
			if tc.want == 200 {
				wantTrace = append(wantTrace, "lateRender", "present")
				wantBody = "conteúdo"
			}
			wantTrace = append(wantTrace, "afterFilter")
			if w.Code != tc.want || w.Body.String() != wantBody || !slices.Equal(trace, wantTrace) {
				t.Fatalf("HTTP %d %q, callbacks = %v; esperava %d %q, %v", w.Code, w.Body.String(), trace, tc.want, wantBody, wantTrace)
			}
		})
	}
}

func TestControllerInterrompeStartupAntesDaAction(t *testing.T) {
	controller := NewController(Component{Startup: func(_ context.Context, e *event.Event[*ControllerRequest]) error {
		e.Data.Response.Status = http.StatusForbidden
		e.Data.Response.Body = []byte("interrompido")
		e.Stop()
		return nil
	}}, Component{Startup: func(context.Context, *event.Event[*ControllerRequest]) error {
		t.Fatal("executou o próximo componente após Stop")
		return nil
	}})
	handler := controller.Handle(func(*ControllerRequest) (Presenter, error) {
		t.Fatal("executou a action após Stop")
		return nil, nil
	})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != 403 || w.Body.String() != "interrompido" {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body)
	}
}
