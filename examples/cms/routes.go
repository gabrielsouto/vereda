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

// bakedRoutes recebe as rotas dos arquivos routes_<tabela>.go criados pelo bake.
var bakedRoutes []func(*http.ServeMux, *view.View, orm.Queryer, orm.Dialect)

func routes(db orm.Queryer, dialect orm.Dialect) http.Handler {
	views := mustViews()
	articles := controller.ArticlesController{Articles: table.NewArticles(db, dialect)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /articles", web.Render(views, "Articles/index", web.Query(articles.Index)))
	mux.HandleFunc("POST /articles", web.Created(articles.Add, controller.Location))
	add := articleForm{
		View: views, Template: "Articles/add",
		Load: articles.LoadAddForm, Save: articles.SaveAdd, Redirect: "/articles",
		Saved: "Artigo salvo.", Failed: "Não foi possível salvar o artigo.",
	}
	edit := articleForm{
		View: views, Template: "Articles/edit", Param: "slug",
		Load: articles.LoadEditForm, Save: articles.Edit, Redirect: "/articles",
		Saved: "Artigo atualizado.", Failed: "Não foi possível atualizar o artigo.",
	}
	mux.Handle("GET /articles/add", add)
	mux.Handle("POST /articles/add", add)
	mux.Handle("GET /articles/edit/{slug}", edit)
	mux.Handle("POST /articles/edit/{slug}", edit)
	mux.HandleFunc("POST /articles/delete/{slug}", web.Post(views, "slug", "/articles", articles.Delete))
	tagged := web.Render(views, "Articles/tagged", web.Param("tags", articles.Tagged))
	mux.HandleFunc("GET /articles/tagged", tagged)
	mux.HandleFunc("GET /articles/tagged/{tags...}", tagged)
	mux.HandleFunc("GET /articles/{slug}", web.Render(views, "Articles/view", web.Param("slug", articles.View)))
	for _, register := range bakedRoutes {
		register(mux, views, db, dialect)
	}

	// Equivale ao CsrfProtectionMiddleware do Application.php. O Go 1.25 traz
	// http.CrossOriginProtection, que recusa POST de outro site pelos cabeçalhos
	// Sec-Fetch-Site e Origin que o navegador envia, sem token no formulário.
	// Pedidos sem esses cabeçalhos, como curl e clientes de API, passam.
	return http.NewCrossOriginProtection().Handler(mux)
}

// articleForm é a tela de formulário de artigos, usada na criação e na edição.
type articleForm = web.Form[entity.ArticleInput, entity.Article, controller.ArticleForm]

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
