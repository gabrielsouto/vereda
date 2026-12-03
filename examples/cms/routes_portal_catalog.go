package main

import (
	"database/sql"
	"embed"
	"encoding/xml"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

//go:embed portalassets
var portalAssets embed.FS

type portalArticle struct {
	XMLName xml.Name         `json:"-" xml:"article"`
	ID      int64            `json:"id" xml:"id"`
	Title   string           `json:"title" xml:"title"`
	Label   string           `json:"label" xml:"label"`
	CSS     string           `json:"-" xml:"-"`
	Trail   view.Breadcrumbs `json:"-" xml:"-"`
}

func registerPortalCatalog(mux *http.ServeMux, views *view.View, articles table.ArticlesTable) {
	const base = "/portal"
	router := web.NewRouterAt(mux, base)
	css, err := router.AssetURL("assets/catalog.css")
	if err != nil {
		panic(err)
	}
	files, err := fs.Sub(portalAssets, "portalassets")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET "+base+"/assets/", http.StripPrefix(base+"/assets", http.FileServerFS(files)))

	router.Handle("catalog:home", "GET /catalogo", web.Present(
		web.Presentation{Views: views, Template: "PortalCatalog/index"},
		func(r *http.Request) (view.Link, error) {
			articleURL, err := router.URL("catalog:article", map[string]string{"id": "10"}, nil)
			return view.Link{Text: "Abrir artigo em destaque", URL: articleURL}, err
		},
	))
	read := func(r *http.Request) (portalArticle, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return portalArticle{}, web.ErrNotFound
		}
		article, err := articles.Find().OneBy(r.Context(), "id", id)
		if errors.Is(err, sql.ErrNoRows) {
			return portalArticle{}, web.ErrNotFound
		}
		if err != nil {
			return portalArticle{}, err
		}
		catalogURL, err := router.URL("catalog:home", nil, url.Values{"origem": {"leitura & pesquisa"}})
		if err != nil {
			return portalArticle{}, err
		}
		label := r.URL.Query().Get("label")
		return portalArticle{
			ID: article.ID, Title: article.Title, Label: label, CSS: css,
			Trail: view.Breadcrumbs{Label: "Localização", Items: []view.Link{
				{Text: "Catálogo & pesquisa", URL: catalogURL}, {Text: article.Title},
			}},
		}, nil
	}
	for _, variant := range []struct {
		name, extension string
		format          web.Format
	}{
		{"catalog:article", "", web.HTMLFormat},
		{"catalog:json", "json", web.JSONFormat},
		{"catalog:xml", "xml", web.XMLFormat},
	} {
		router.HandleRoute(variant.name, "GET /catalogo/{id}", web.RouteOptions{
			Extension: variant.extension,
			Patterns:  map[string]string{"id": "[1-9][0-9]{0,17}"},
		}, web.Present(web.Presentation{Format: variant.format, Views: views, Template: "PortalCatalog/article"}, read))
	}
}
