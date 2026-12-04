package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/diagnostics"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/logging"
	"github.com/gabrielsouto/vereda/web"
)

type profileReport struct {
	RequestID  string              `json:"request_id"`
	Action     string              `json:"action"`
	Route      string              `json:"route"`
	DurationUS int64               `json:"duration_us"`
	Queries    []diagnostics.Query `json:"queries"`
	Cache      []cache.Lookup      `json:"cache"`
}

func registerProfile(router web.RouteScope, articles table.ArticlesTable) {
	router.Handle("profile", "GET /profile", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		w.Header().Set("Cache-Control", "private, no-store")
		id := r.URL.Query().Get("article")
		if id != "10" && id != "20" {
			web.ReplyJSON(w, 200, nil, web.HTTPError{Status: 422, Message: "Artigo de diagnóstico inválido"})
			return
		}
		ctx, reads := cache.WithTrace(r.Context())
		queries := &diagnostics.Trace{}
		// A sondagem parte de um cache vazio em cada requisição.
		local := cache.Cache{Name: "profile", Store: &cache.Memory{}}
		articles := articles
		articles.DB = queries.Reads(articles.DB)
		key := "article-" + id
		var title string
		if _, err := local.Read(ctx, key, &title); err != nil {
			web.ReplyJSON(w, 200, nil, err)
			return
		}
		number, _ := strconv.ParseInt(id, 10, 64) // ID já validado acima.
		article, err := articles.Find().OneBy(ctx, "id", number)
		if err == nil {
			err = local.Write(ctx, key, article.Title)
		}
		if err == nil {
			_, err = local.Read(ctx, key, &title)
		}
		if err != nil {
			web.ReplyJSON(w, 200, nil, err)
			return
		}
		web.ReplyJSON(w, 200, profileReport{
			RequestID: logging.RequestID(ctx), Action: "Diagnostics.profile", Route: r.Pattern,
			DurationUS: time.Since(started).Microseconds(), Queries: queries.Queries(), Cache: reads.Lookups(),
		}, nil)
	}))
}
