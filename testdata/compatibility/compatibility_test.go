// Estes exemplos são copiados por validar-modulo.py para um módulo consumidor.
package compatibility

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gabrielsouto/vereda/app"
	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/collection"
	"github.com/gabrielsouto/vereda/command"
	"github.com/gabrielsouto/vereda/config"
	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/container"
	"github.com/gabrielsouto/vereda/diagnostics"
	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/lock"
	"github.com/gabrielsouto/vereda/logging"
	"github.com/gabrielsouto/vereda/mailer"
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/nested"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/queue"
	"github.com/gabrielsouto/vereda/schema"
	"github.com/gabrielsouto/vereda/search"
	"github.com/gabrielsouto/vereda/testsuite"
	"github.com/gabrielsouto/vereda/text"
	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
	_ "modernc.org/sqlite"
)

type note struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Author string `json:"author,omitempty"`
}

func checked(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAplicacaoConsumidora(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	checked(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(ctx, `CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
		INSERT INTO authors VALUES (1, 'Lia');
		CREATE TABLE notes (id INTEGER PRIMARY KEY, title TEXT NOT NULL, author_id INTEGER REFERENCES authors(id));`)
	checked(t, err)

	notes := orm.Table[note]{DB: db, Dialect: orm.SQLite, Projection: orm.Projection[note]{
		Name: "notes", Columns: []string{"id", "title"},
		Targets: func(n *note) []any { return []any{&n.ID, &n.Title} },
	}, Events: &orm.TableEvents[note]{}}
	authors := orm.BelongsTo[note]{ForeignKey: "author_id", Projection: orm.Projection[note]{
		Name: "authors", Columns: []string{"name"}, Targets: func(n *note) []any { return []any{&n.Author} },
	}}
	commits := testsuite.Watch(t, &notes.Events.Writes, orm.AfterCommit, func(e orm.WriteEvent[note]) int64 { return e.Record.ID })
	_, err = notes.SaveGraph(ctx, note{ID: 7, Title: "Pauta de água"}, orm.SavePlan[note]{Save: func(ctx context.Context, q orm.Queryer, n *note) error {
		_, err := q.ExecContext(ctx, "INSERT INTO notes (id, title, author_id) VALUES (?, ?, 1)", n.ID, n.Title)
		return err
	}})
	checked(t, err)
	commits.Assert(t, int64(7))

	type settings struct{ Prefix string }
	files := fstest.MapFS{"app.json": {Data: []byte(`{"Prefix":"/api"}`)}}
	cfg, err := config.Load(config.JSON[settings](files, "app.json"))
	checked(t, err)
	const tableKey container.Key[orm.Table[note]] = "Notes"
	catalog := &cache.Cache{Name: "notes", Store: &cache.Memory{}}
	booted := false
	var mux *http.ServeMux
	runtime, err := app.New(app.Plugin{
		Name:     "Notes",
		Services: func(reg *container.Registry) error { return container.Instance(reg, tableKey, notes) },
		Events: func(bus *event.Bus[*app.Application]) error {
			bus.On(app.Ready, 0, func(context.Context, *event.Event[*app.Application]) error { booted = true; return nil })
			return nil
		},
		Routes: func(ctx context.Context, router *web.Router, runtime *app.Application) error {
			table, err := container.Resolve(runtime.Services.Scope(ctx), tableKey)
			if err != nil {
				return err
			}
			mux = http.NewServeMux()
			web.NewRouterAt(mux, cfg.Prefix).Scope("/", "").Resources("notes", "id", web.ResourceActions{
				Index: web.JSON(func(r *http.Request) ([]note, error) {
					return table.Find().Contain(authors).OrderByID().Cache(catalog, "all").All(r.Context())
				}),
			})
			router.Handle("notes", "GET /api/", mux)
			return nil
		},
	}).Start(ctx)
	checked(t, err)
	if !booted {
		t.Fatal("evento de prontidão ausente")
	}
	browser := testsuite.NewBrowser(t, runtime)
	for range 2 {
		response, err := browser.Do(ctx, "GET", "/api/notes", nil, nil)
		checked(t, err)
		response.AssertStatus(t, 200)
		var rows []note
		response.DecodeJSON(t, &rows)
		count, err := collection.Reduce(collection.FromSlice(rows), 0, func(n int, row note) int {
			if text.Slug(row.Title) == "Pauta-de-agua" && row.Author == "Lia" {
				n++
			}
			return n
		})
		checked(t, err)
		if count != 1 {
			t.Fatalf("registros: %+v", rows)
		}
	}
	consoleApp := console.New("consumer")
	checked(t, command.Routes(consoleApp, func() ([]*http.ServeMux, error) { return []*http.ServeMux{mux}, nil }))
	var out, stderr bytes.Buffer
	if code := consoleApp.Execute(ctx, []string{"routes", "list"}, console.Streams{Out: &out, Err: &stderr}); code != 0 ||
		!strings.Contains(out.String(), "/api/notes") {
		t.Fatalf("rotas: %d %q %q", code, &out, &stderr)
	}
}

func TestViewsValidacaoEDados(t *testing.T) {
	files := fstest.MapFS{
		"layout/default.html": {Data: []byte(`<main>{{template "content" .}}</main>`)},
		"Notes/index.html":    {Data: []byte(`{{define "content"}}{{template "cell/title" (cell "title")}}{{end}}`)},
		"cell/title.html":     {Data: []byte(`<h1>{{.}}</h1>`)},
	}
	views, err := view.NewConfigured(files, view.Config{
		Cells: map[string]view.Cell{"title": view.NewCell(func(*http.Request) (string, error) { return "<Pauta>", nil })},
		Themes: map[string]fs.FS{"special": fstest.MapFS{
			"cell/title.html": {Data: []byte(`<h2>{{.}}</h2>`)},
		}},
	})
	checked(t, err)
	var buf bytes.Buffer
	checked(t, views.RenderTheme(&buf, httptest.NewRequest("GET", "/", nil), "special", "Notes/index", nil))
	if got := buf.String(); got != "<main><h2>&lt;Pauta&gt;</h2></main>" {
		t.Fatalf("HTML: %s", got)
	}
	updated, err := nested.Set(map[string]any{}, "article.title", "Pauta")
	checked(t, err)
	if value, ok := nested.Get(updated, "article.title"); !ok || value != "Pauta" {
		t.Fatalf("valor: %v %v", value, ok)
	}
	errs := validation.Errors{}
	errs.Add("article.title", "required", "Informe o título")
	if errs.Err() == nil {
		t.Fatal("erro de validação ausente")
	}
}

func TestInfraestruturaConsumida(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	checked(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	migration, err := schema.Migration(1, "create_catalog", migrate.SQLite,
		schema.CreateTable(schema.Table{Name: "catalog", Columns: []schema.Column{schema.ID()}, PrimaryKey: []string{"id"}}))
	checked(t, err)
	runner := migrate.Runner{DB: db, Dialect: migrate.SQLite, Migrations: []migrate.Migration{migration}}
	checked(t, runner.Apply(ctx))
	trace := &diagnostics.Trace{}
	rows, err := trace.Reads(db).QueryContext(ctx, "SELECT id FROM catalog")
	checked(t, err)
	checked(t, rows.Close())
	if len(trace.Queries()) != 1 {
		t.Fatal("consulta ausente no diagnóstico")
	}
	checked(t, runner.Rollback(ctx))

	locker := &lock.Locker{Engine: &lock.Memory{}}
	acquired, err := locker.Acquire(ctx, "publish", time.Second)
	checked(t, err)
	if acquired == nil {
		t.Fatal("lock ocupado")
	}
	defer func() { _, _ = acquired.Release(ctx) }()
	backend := &queue.Memory{}
	_, err = (queue.Client{Backend: backend}).Push(ctx, "publish", note{ID: 7, Title: "Pauta"}, queue.Options{})
	checked(t, err)
	logs := &testsuite.Logs{}
	logger := logging.New(logging.Destination{Handler: logs.Logger(nil).Handler(), AnyChannel: true})
	worker := &queue.Worker{Backend: backend, Handlers: map[string]queue.Handler{
		"publish": queue.Handle(func(ctx context.Context, n note, _ queue.Job) error {
			logger.Log(ctx, slog.LevelInfo, "pauta publicada", "id", n.ID)
			return nil
		}),
	}}
	outcome, err := worker.RunOnce(ctx)
	checked(t, err)
	entries, err := logs.Entries()
	checked(t, err)
	if outcome == nil || outcome.Result != queue.Acked || len(entries) != 1 {
		t.Fatalf("worker: %+v, logs: %+v", outcome, entries)
	}
	msg := &mailer.Message{From: mailer.Addr("cms@example.org", ""), To: []mailer.Address{mailer.Addr("lia@example.org", "")},
		Subject: "Pauta publicada", Text: "Pauta de água"}
	raw, err := msg.Bytes()
	checked(t, err)
	email, err := mailer.Parse(raw)
	checked(t, err)
	if email.Subject != msg.Subject {
		t.Fatalf("e-mail: %+v", email)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/catalog/_search" {
			t.Errorf("consulta: %s %s", r.Method, r.URL)
		}
		fmt.Fprint(w, `{"hits":{"total":{"relation":"eq","value":1},"hits":[{"_source":{"id":7,"title":"Pauta"}}]}}`)
	}))
	defer server.Close()
	client, err := search.New(server.URL, nil)
	checked(t, err)
	index, err := search.OpenIndex[note](client, "catalog")
	checked(t, err)
	result, err := index.Search(ctx, search.Request{Query: json.RawMessage(`{"match_all":{}}`), Size: 10})
	checked(t, err)
	if result.Total != 1 || len(result.Documents) != 1 || result.Documents[0].ID != 7 {
		t.Fatalf("busca: %+v", result)
	}
}
