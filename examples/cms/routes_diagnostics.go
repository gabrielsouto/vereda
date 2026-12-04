package main

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/logging"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

var cmsSecurity = web.SecurityHeaders{
	NoSniff:        true,
	FrameOptions:   "DENY",
	ReferrerPolicy: "same-origin",
	CSP:            "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'",
}

func registerDiagnostics(mux *http.ServeMux, views *view.View, logger *slog.Logger, articles table.ArticlesTable) {
	router := web.NewRouter(mux).Scope("/diagnostics", "diagnostics:")
	registerProfile(router, articles)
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
		case "logging":
			// A consulta vai ao canal queries, o evento ao canal audit e o erro
			// ao destino de erros, todos com o request_id do contexto.
			q := r.URL.Query().Get("q")
			found, err := articles.Find().Where(orm.Condition{SQL: "{this}.title LIKE ?", Args: []any{"%" + q + "%"}}).All(r.Context())
			if err != nil {
				return "", err
			}
			logging.Channel(logger, "audit").InfoContext(r.Context(), "consulta de diagnóstico",
				"q", q, "token", r.URL.Query().Get("token"), "results", len(found))
			return "", web.HTTPError{
				Status: http.StatusServiceUnavailable, Message: "Serviço indisponível",
				Cause: errors.New("índice de busca fora do ar"),
			}
		case "panic":
			panic("detalhe privado do diagnóstico")
		default:
			return "", web.ErrNotFound
		}
	}))
}
