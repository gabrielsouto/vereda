package main

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/gabrielsouto/vereda/examples/cms/controller"
	"github.com/gabrielsouto/vereda/web"
)

const editionHost = "revista.example.org"
const archiveHost = "arquivo.example.org"

type editionResponse struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Edition string `json:"edition"`
	Query   string `json:"q"`
}

func registerEditions(mux *http.ServeMux, articles controller.ArticlesController) {
	router := web.NewRouterAt(mux, "/portal")
	editions := router.Scope("/", "editions:")
	destination := web.Destination{Controller: "Editions", Action: "view"}
	patterns := map[string]string{"id": "[1-9][0-9]{0,17}"}
	read := func(r *http.Request, edition string) (editionResponse, error) {
		article, err := resourceArticle(r.Context(), articles, r.PathValue("id"))
		if err != nil {
			return editionResponse{}, err
		}
		return editionResponse{ID: article.ID, Title: article.Title, Edition: edition, Query: r.URL.Query().Get("q")}, nil
	}
	jsonEdition := func(edition string) http.Handler {
		return web.JSON(func(r *http.Request) (editionResponse, error) { return read(r, edition) })
	}
	editions.HandleRoute("json", "GET /edicoes/{id}", web.RouteOptions{
		Destination: destination, Host: editionHost, Extension: "json", Patterns: patterns,
	}, jsonEdition("revista"))
	editions.HandleRoute("archive", "GET /edicoes/{id}", web.RouteOptions{
		Destination: destination, Host: archiveHost, Extension: "json", Patterns: patterns,
	}, jsonEdition("arquivo"))
	editions.HandleRoute("text", "GET /edicoes/{id}", web.RouteOptions{
		Destination: destination, Host: editionHost, Extension: "txt", Patterns: patterns,
	}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		edition, err := read(r, "revista")
		if err != nil {
			web.ReplyJSON(w, http.StatusOK, edition, err)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "%d | %s | %s\n", edition.ID, edition.Title, edition.Query)
	}))
	editions.HandleRoute("preview", "GET /previas/{id}", web.RouteOptions{
		Extension: "json", Patterns: patterns,
	}, jsonEdition("previa"))

	mux.HandleFunc("GET /edition-links", web.JSON(func(r *http.Request) (map[string]string, error) {
		query := url.Values{"q": {"pauta recente"}}
		params := map[string]string{"id": "10"}
		absolute := web.RouteURL{Params: params, Query: query, Scheme: "https", Host: editionHost, Extension: "json"}
		links := make(map[string]string, 5)
		byName, err := router.URLForName("editions:json", absolute)
		if err != nil {
			return nil, err
		}
		links["by_name"] = byName
		if links["by_destination"], err = router.URLForDestination(destination, absolute); err != nil {
			return nil, err
		}
		absolute.Host = archiveHost
		if links["archive"], err = router.URLForDestination(destination, absolute); err != nil {
			return nil, err
		}
		absolute.Host, absolute.Extension = editionHost, "txt"
		if links["text"], err = router.URLForDestination(destination, absolute); err != nil {
			return nil, err
		}
		links["relative"], err = router.URLForName("editions:preview", web.RouteURL{Params: params, Query: query})
		return links, err
	}))
}
