package main

import (
	"context"
	"crypto/rand"
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"strings"

	"github.com/gabrielsouto/vereda/app"
	"github.com/gabrielsouto/vereda/examples/cms/controller"
	"github.com/gabrielsouto/vereda/examples/cms/controller/admin"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	"github.com/gabrielsouto/vereda/examples/cms/form"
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

// sessionKey assina cookies auxiliares. Sem SESSION_KEY, a chave é sorteada no início.
var sessionKey = func() []byte {
	key := make([]byte, 32)
	rand.Read(key)
	return key
}()

func routes(db orm.Queryer, dialect orm.Dialect) http.Handler {
	return routesWithDiagnostics(db, dialect, os.Getenv("VEREDA_HTTP_DIAGNOSTICS") == "1", slog.Default())
}

func routesWithDiagnostics(db orm.Queryer, dialect orm.Dialect, diagnostics bool, logger *slog.Logger) http.Handler {
	handler, err := buildRoutes(db, dialect, diagnostics, logger)
	if err != nil {
		panic(err)
	}
	return handler
}

func buildRoutes(db orm.Queryer, dialect orm.Dialect, diagnostics bool, logger *slog.Logger) (http.Handler, error) {
	handler, _, err := buildApp(db, dialect, diagnostics, logger)
	return handler, err
}

// buildApp devolve também os dois ServeMux da aplicação, na ordem do
// despacho: o público, com as rotas de diagnóstico, portal e políticas, e o
// principal, atrás da autenticação. Os comandos de rotas leem os dois.
func buildApp(db orm.Queryer, dialect orm.Dialect, diagnostics bool, logger *slog.Logger) (http.Handler, []*http.ServeMux, error) {
	mux := http.NewServeMux()
	named := web.NewRouter(mux)
	views := mustViews(template.FuncMap{
		"articleURL": func(action, slug string) (string, error) {
			return named.URL("articles:"+action, map[string]string{"slug": slug}, nil)
		},
		"adminArticlesURL": func(action string, slugs ...string) (string, error) {
			var params map[string]string
			if len(slugs) > 0 {
				params = map[string]string{"slug": slugs[0]}
			}
			return named.URL("admin:articles:"+action, params, nil)
		},
	})
	users := table.NewUsers(db, dialect)
	authn := web.Auth[entity.User]{
		Key:      sessionKey,
		Store:    &web.MemorySessionStore[int64]{},
		Load:     func(ctx context.Context, id int64) (entity.User, error) { return users.Get(ctx, id) },
		Label:    func(u entity.User) string { return u.Email },
		LoginURL: "/users/login",
	}
	protect := authn.Require
	contact := form.Contact(views)
	mux.Handle("GET /contact", contact)
	mux.Handle("POST /contact", contact)
	categoryWrites := registerCategoryRoutes(mux, db, dialect, protect)
	articles := controller.ArticlesController{Articles: table.NewArticles(db, dialect)}
	catalogCache, err := data.CatalogCache()
	if err != nil {
		return nil, nil, err
	}
	articles.Articles.Cache = catalogCache
	registry, err := catalogRegistry(&articles.Articles)
	if err != nil {
		panic(err)
	}
	dependencies, err := registry.Build(context.Background())
	if err != nil {
		panic(err)
	}
	registerCatalogRoute(mux, dependencies)
	collections := controller.ArticleCollectionsController{Articles: articles.Articles}
	mux.HandleFunc("GET /article-collections", web.JSON(web.Query(collections.Index)))
	articleEvents := controller.ArticleEventsController{Articles: articles.Articles}
	mux.Handle("POST /article-events", protect(web.JSONCommand(articleEvents.Run)))
	mux.Handle("POST /article-validation/create", protect(web.JSONCommand(articles.ValidateCreate)))
	mux.Handle("POST /article-validation/import", protect(web.JSONCommand(articles.ValidateImport)))
	mux.Handle("POST /article-validation/edit/{slug}", protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.JSONCommand(func(ctx context.Context, input entity.ArticleValidationInput) (controller.ArticleValidationResult, error) {
			return articles.ValidateEdit(ctx, r.PathValue("slug"), input)
		})(w, r)
	})))
	registerResources(named, articles)
	registerEditions(mux, articles)
	registerEditorialSummary(mux, articles)
	registerConfiguredHTTPClient(mux)
	translations := controller.TranslationsController{Articles: articles.Articles}
	mux.HandleFunc("GET /article-translations/{slug}", web.JSON(translations.Read))
	mux.Handle("POST /article-translations", protect(web.JSONCommand(translations.Save)))
	notes := controller.EditorialNotesController{Notes: table.NewEditorialNotes(db, dialect)}
	mux.Handle("GET /editorial-notes/{id}", protect(web.JSON(web.Param("id", notes.View))))
	editorialWrites := map[string]http.Handler{
		"/editorial-notes":        web.JSONCommand(notes.Add),
		"/editorial-notes/edit":   web.JSONCommand(notes.Edit),
		"/editorial-notes/touch":  web.JSONCommand(notes.Touch),
		"/editorial-notes/delete": web.JSONCommand(notes.Delete),
	}
	for path, action := range editorialWrites {
		mux.Handle("POST "+path, protect(action))
	}
	accounts := controller.UsersController{Users: users, Auth: authn, Views: views}

	login := web.FormProtection{Key: sessionKey, Required: []string{"email", "password"}}.
		Middleware(http.HandlerFunc(accounts.Login))
	mux.Handle("GET /users/login", login)
	mux.Handle("POST /users/login", login)
	mux.HandleFunc("GET /users/logout", accounts.Logout)

	// Leitura aberta, como allowUnauthenticated(['index', 'view', 'tags']) no tutorial.
	mux.HandleFunc("GET /articles", web.Render(views, "Articles/index", web.Query(articles.Index)))
	tagged := web.Render(views, "Articles/tagged", web.Param("tags", articles.Tagged))
	mux.HandleFunc("GET /articles/tagged", tagged)
	mux.HandleFunc("GET /articles/tagged/{tags...}", tagged)
	named.HandleRoute("articles:view", "GET /articles/{slug}", web.RouteOptions{
		Destination: web.Destination{Controller: "Articles", Action: "view"},
	}, web.Render(views, "Articles/view", web.Param("slug", articles.View)))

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

	adminRoutes := named.Prefix("Admin").With(protect)
	adminArticles := adminRoutes.Scope("/articles", "articles:")
	editor := admin.ArticlesController{Articles: articles.Articles}
	adminArticles.Handle("index", "GET /", web.Render(views, "Admin/Articles/index", web.Query(editor.Index)))
	adminArticles.Handle("view", "GET /{slug}", web.Render(views, "Admin/Articles/view", web.Param("slug", editor.View)))
	adminIndex, err := adminArticles.URL("index", nil, nil)
	if err != nil {
		panic(err)
	}
	adminRoutes.Handle("home", "GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, adminIndex, http.StatusFound)
	}))

	for _, register := range bakedRoutes {
		register(mux, views, db, dialect, protect)
	}

	// O Cake exige token nos formulários e permite JSON na API. A proteção de
	// origem também se aplica às requisições JSON.
	csrf := web.CSRF{Key: sessionKey, Skip: func(r *http.Request) bool {
		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if r.Method != http.MethodPost || contentType != "application/json" {
			return false
		}
		return r.URL.Path == "/articles" || r.URL.Path == "/article-translations" || r.URL.Path == "/article-events" || r.URL.Path == "/contact" ||
			strings.HasPrefix(r.URL.Path, "/article-validation/") || categoryWrites[r.URL.Path] || editorialWrites[r.URL.Path] != nil
	}}
	public := http.NewServeMux()
	registerJournal(public)
	registerReadingRoom(public, articles.Articles)
	registerPortalCatalog(public, views, articles.Articles)
	registerUtilityCatalog(public, articles.Articles)
	settings, err := loadPluginCatalog(os.LookupEnv)
	if err != nil {
		return nil, nil, err
	}
	plugins, err := app.New(catalogPlugin(articles.Articles, settings)).Start(context.Background())
	if err != nil {
		return nil, nil, err
	}
	public.Handle("GET /plugin-catalog", plugins)
	registerHTTPPolicies(public, authn)
	registerArticleAccess(public, authn, users, articles.Articles)
	if diagnostics {
		registerDiagnostics(public, views, logger, articles.Articles)
	}
	public.Handle("/", csrf.Middleware(authn.Middleware(mux)))
	errors := web.ErrorHandler{Views: views, Logger: logger}
	return cmsSecurity.Middleware(errors.Middleware(http.NewCrossOriginProtection().Handler(public))), []*http.ServeMux{public, mux}, nil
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
