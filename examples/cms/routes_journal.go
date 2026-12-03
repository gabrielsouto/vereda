package main

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"time"

	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

//go:embed publicpages
var journalTemplates embed.FS

func registerJournal(mux *http.ServeMux) {
	dir, err := fs.Sub(journalTemplates, "publicpages")
	if err != nil {
		panic(err)
	}
	views, err := view.New(dir)
	if err != nil {
		panic(err)
	}
	modified := time.Date(2025, time.July, 9, 12, 0, 0, 0, time.UTC)
	catalog := map[string]web.Page{
		"sobre": {
			Template: "journal",
			Data:     journalPage{Title: "Sobre o jornal", Text: "O jornal reúne as pautas e as notas da redação."},
			Validators: web.CacheValidators{
				ETag: `"jornal-sobre-v1"`, LastModified: modified,
			},
		},
		"criterios": {
			Template: "journal",
			Data:     journalPage{Title: "Critérios editoriais", Text: "As pautas passam por revisão antes da publicação."},
			Validators: web.CacheValidators{
				ETag: `"jornal-criterios-v1"`, LastModified: modified,
			},
		},
	}
	pages := web.Pages(views, "page", catalog)
	controller := web.NewController(journalComponent(), web.CheckHTTPCache(), web.Component{BeforeRender: recordJournal("render")})
	mux.Handle("GET /journal/{page}", controller.Handle(journalAction("display", pages)))
	mux.Handle("GET /journal-preview/{page}", controller.Handle(journalAction("preview", pages)))
}

type journalPage struct {
	Title string
	Text  string
}

func journalComponent() web.Component {
	return web.Component{
		BeforeFilter: func(_ context.Context, e *event.Event[*web.ControllerRequest]) error {
			traceJournal(e.Data.Response.Header, "beforeFilter")
			if e.Data.Request.URL.Query().Get("closed") == "1" {
				e.Data.Response.Status = http.StatusForbidden
				e.Data.Response.Header.Set("Content-Type", "text/plain; charset=utf-8")
				e.Data.Response.Body = []byte("Página indisponível\n")
				e.Stop()
			}
			return nil
		},
		Startup:      recordJournal("startup"),
		BeforeRender: recordJournal("beforeRender"),
		AfterFilter:  recordJournal("afterFilter"),
	}
}

func recordJournal(stage string) event.Listener[*web.ControllerRequest] {
	return func(_ context.Context, e *event.Event[*web.ControllerRequest]) error {
		traceJournal(e.Data.Response.Header, stage)
		return nil
	}
}

func journalAction(action string, pages web.ControllerAction) web.ControllerAction {
	return func(current *web.ControllerRequest) (web.Presenter, error) {
		traceJournal(current.Response.Header, "action:"+action)
		return pages(current)
	}
}

func traceJournal(headers http.Header, step string) {
	trace := headers.Get("X-Controller-Trace")
	if trace != "" {
		trace += ","
	}
	headers.Set("X-Controller-Trace", trace+step)
}
