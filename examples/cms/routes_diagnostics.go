package main

import (
	"errors"
	"net/http"

	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

var cmsSecurity = web.SecurityHeaders{
	NoSniff:        true,
	FrameOptions:   "DENY",
	ReferrerPolicy: "same-origin",
	CSP:            "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'",
}

func registerDiagnostics(mux *http.ServeMux, views *view.View) {
	router := web.NewRouter(mux).Scope("/diagnostics", "diagnostics:")
	secure := router.With(web.HTTPS{Host: "cms.example.org", HSTS: "max-age=86400"}.Middleware)
	ok := web.JSON(func(*http.Request) (map[string]string, error) {
		return map[string]string{"status": "ok"}, nil
	})
	secure.Handle("https", "GET /secure", ok)
	secure.Handle("", "POST /secure", ok)
	router.Handle("result", "GET /{scenario}", web.Render(views, "Diagnostics/index", func(r *http.Request) (string, error) {
		switch r.PathValue("scenario") {
		case "ok":
			return "Diagnóstico HTTP", nil
		case "domain":
			return "", web.HTTPError{
				Status:  http.StatusConflict,
				Message: "A revisão já foi encerrada.",
				Cause:   errors.New("estado interno: revisão editorial encerrada"),
			}
		case "panic":
			panic("detalhe privado do diagnóstico")
		default:
			return "", web.ErrNotFound
		}
	}))
}
