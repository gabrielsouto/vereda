package main

import (
	"embed"
	"io/fs"
	"net/http"

	"example.org/vereda-cms/controller"
	"example.org/vereda-cms/model/entity"
	"example.org/vereda-cms/model/table"
	"example.org/vereda/orm"
	"example.org/vereda/view"
	"example.org/vereda/web"
)

//go:embed templates
var templates embed.FS

func routes(db orm.Queryer, dialect orm.Dialect) http.Handler {
	views := mustViews()
	articles := controller.ArticlesController{Articles: table.NewArticles(db, dialect)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /articles", web.Render(views, "Articles/index", web.Query(articles.Index)))
	mux.HandleFunc("POST /articles", web.Created(articles.Add, controller.Location))
	mux.Handle("GET /articles/add", addForm(views, articles))
	mux.Handle("POST /articles/add", addForm(views, articles))
	mux.HandleFunc("GET /articles/{slug}", web.Render(views, "Articles/view", web.Param("slug", articles.View)))

	// Equivale ao CsrfProtectionMiddleware do Application.php. O Go 1.25 traz
	// http.CrossOriginProtection, que recusa POST de outro site pelos cabeçalhos
	// Sec-Fetch-Site e Origin que o navegador envia, sem token no formulário.
	// Pedidos sem esses cabeçalhos, como curl e clientes de API, passam.
	return http.NewCrossOriginProtection().Handler(mux)
}

// addForm liga a tela de criação à mesma action Add da API JSON.
func addForm(views *view.View, articles controller.ArticlesController) web.Form[entity.ArticleInput, entity.Article, controller.AddForm] {
	return web.Form[entity.ArticleInput, entity.Article, controller.AddForm]{
		View:     views,
		Template: "Articles/add",
		Load:     articles.LoadAddForm,
		Save:     articles.Add,
		Redirect: "/articles",
		Saved:    "Artigo salvo.",
		Failed:   "Não foi possível salvar o artigo.",
	}
}

// mustViews lê os templates embutidos no executável. Um template inválido
// interrompe a inicialização, em vez de falhar na primeira requisição.
func mustViews() *view.View {
	dir, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	v, err := view.New(dir)
	if err != nil {
		panic(err)
	}
	return v
}
