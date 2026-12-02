package main

import (
	"context"
	"crypto/rand"
	"embed"
	"html/template"
	"io/fs"
	"net/http"

	"github.com/gabrielsouto/vereda/examples/cms/controller"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

//go:embed templates
var templates embed.FS

// bakedRoutes recebe as rotas dos arquivos routes_<tabela>.go criados pelo bake.
// protect exige login, como as actions fora de allowUnauthenticated() no Cake.
var bakedRoutes []func(mux *http.ServeMux, views *view.View, db orm.Queryer, dialect orm.Dialect, protect func(http.Handler) http.Handler)

// sessionKey assina o cookie de sessão. O main a lê de SESSION_KEY; sem ela,
// uma chave aleatória vale enquanto o processo roda, e as sessões caem ao reiniciar.
var sessionKey = func() []byte {
	key := make([]byte, 32)
	rand.Read(key)
	return key
}()

func routes(db orm.Queryer, dialect orm.Dialect) http.Handler {
	mux := http.NewServeMux()
	named := web.NewRouter(mux)
	views := mustViews(template.FuncMap{
		"articleURL": func(action, slug string) (string, error) {
			return named.URL("articles:"+action, map[string]string{"slug": slug}, nil)
		},
	})
	users := table.NewUsers(db, dialect)
	authn := web.Auth[entity.User]{
		Key:      sessionKey,
		Load:     func(ctx context.Context, id int64) (entity.User, error) { return users.Get(ctx, id) },
		Label:    func(u entity.User) string { return u.Email },
		LoginURL: "/users/login",
	}
	protect := authn.Require
	articles := controller.ArticlesController{Articles: table.NewArticles(db, dialect)}
	accounts := controller.UsersController{Users: users, Auth: authn, Views: views}

	mux.HandleFunc("GET /users/login", accounts.Login)
	mux.HandleFunc("POST /users/login", accounts.Login)
	mux.HandleFunc("GET /users/logout", accounts.Logout)

	// Leitura aberta, como allowUnauthenticated(['index', 'view', 'tags']) no tutorial.
	mux.HandleFunc("GET /articles", web.Render(views, "Articles/index", web.Query(articles.Index)))
	tagged := web.Render(views, "Articles/tagged", web.Param("tags", articles.Tagged))
	mux.HandleFunc("GET /articles/tagged", tagged)
	mux.HandleFunc("GET /articles/tagged/{tags...}", tagged)
	named.Handle("articles:view", "GET /articles/{slug}", web.Render(views, "Articles/view", web.Param("slug", articles.View)))

	// Escrita só com login; editar e excluir só para o autor (ArticlesController.owned).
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
	mux.Handle("POST /articles", protect(web.Created(articles.Add, controller.Location)))
	mux.Handle("GET /articles/add", protect(add))
	mux.Handle("POST /articles/add", protect(add))
	named.Handle("articles:edit", "GET /articles/edit/{slug}", protect(edit))
	mux.Handle("POST /articles/edit/{slug}", protect(edit))
	named.Handle("articles:delete", "POST /articles/delete/{slug}", protect(web.Post(views, "slug", "/articles", articles.Delete)))

	for _, register := range bakedRoutes {
		register(mux, views, db, dialect, protect)
	}

	// Equivale ao CsrfProtectionMiddleware do Application.php. O Go 1.25 traz
	// http.CrossOriginProtection, que recusa POST de outro site pelos cabeçalhos
	// Sec-Fetch-Site e Origin que o navegador envia, sem token no formulário.
	// Pedidos sem esses cabeçalhos, como curl e clientes de API, passam.
	// Dentro dele, authn.Middleware carrega o usuário da sessão, como o AuthenticationMiddleware.
	return http.NewCrossOriginProtection().Handler(authn.Middleware(mux))
}

// articleForm é a tela de formulário de artigos, usada na criação e na edição.
type articleForm = web.Form[entity.ArticleInput, entity.Article, controller.ArticleForm]

// mustViews lê os templates embutidos no executável. Um template inválido
// interrompe a inicialização, em vez de falhar na primeira requisição.
func mustViews(helpers template.FuncMap) *view.View {
	dir, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	v, err := view.NewWithHelpers(dir, helpers)
	if err != nil {
		panic(err)
	}
	return v
}
