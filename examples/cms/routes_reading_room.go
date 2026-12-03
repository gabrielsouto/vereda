package main

import (
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"net/http"

	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

//go:embed readingroom
var readingRoomTemplates embed.FS

type featuredArticle struct {
	Title string
	Found bool
}

func registerReadingRoom(mux *http.ServeMux, articles table.ArticlesTable) {
	base, err := fs.Sub(readingRoomTemplates, "readingroom/base")
	if err != nil {
		panic(err)
	}
	caderno, err := fs.Sub(readingRoomTemplates, "readingroom/caderno")
	if err != nil {
		panic(err)
	}
	featured := view.NewCell(func(r *http.Request) (featuredArticle, error) {
		article, err := articles.Find().OneBy(r.Context(), "id", 10)
		if errors.Is(err, sql.ErrNoRows) {
			return featuredArticle{}, nil
		}
		return featuredArticle{Title: article.Title, Found: err == nil}, err
	})
	views, err := view.NewConfigured(base, view.Config{
		Cells:  map[string]view.Cell{"featured": featured},
		Themes: map[string]fs.FS{"caderno": caderno},
	})
	if err != nil {
		panic(err)
	}
	pages := web.Pages(views, "page", map[string]web.Page{
		"inicio":  {Template: "ReadingRoom/index", Data: "Leitura & pesquisa"},
		"caderno": {Template: "ReadingRoom/notebook", Theme: "caderno", Data: "Notas <em>em revisão</em>"},
	})
	mux.Handle("GET /reading-room/{page}", web.NewController().Handle(pages))
}
