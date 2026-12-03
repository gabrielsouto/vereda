package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/event"
	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/testsuite"
)

const suiteTitle = "Pauta isolada da suíte"

func suiteArticle(ctx context.Context, db orm.Queryer) error {
	_, err := db.ExecContext(ctx, "INSERT INTO articles (id, title, slug, user_id) VALUES (55, ?, 'pauta-da-suite', 7)", suiteTitle)
	return err
}

func TestSuiteIsolaMesmaFixtureEmDoisCasos(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct{ name, change string }{
		{"edita", "Mudança local do primeiro teste"},
		{"recomeça", "Mudança local do segundo teste"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := testsuite.WithFixtures(t.Context(), db, []testsuite.Fixture{suiteArticle}, func(ctx context.Context, conn orm.Queryer) error {
				client := testsuite.NewBrowser(t, routes(conn, orm.SQLite))
				const path = "/api/access/articles/55"
				get := func(want string) {
					t.Helper()
					response := suiteRequest(t, ctx, client, http.MethodGet, path, "", nil)
					response.AssertStatus(t, http.StatusOK)
					var item accessArticle
					response.DecodeJSON(t, &item)
					if item.Method != "session" || item.Article.ID != 55 || item.Article.Title != want {
						t.Fatalf("resposta protegida = %+v, esperava %q", item, want)
					}
				}
				suiteRequest(t, ctx, client, http.MethodGet, path, "", nil).AssertStatus(t, http.StatusUnauthorized)
				suiteSignIn(t, ctx, client)
				get(suiteTitle)
				if _, err := conn.ExecContext(ctx, "UPDATE articles SET title = ? WHERE id = 55", tc.change); err != nil {
					return err
				}
				get(tc.change)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			assertFixtureAbsent(t, db)
		})
	}
}

func TestSuiteLimpaFixtureQuandoPreparacaoOuInicioFalha(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	setupErr := errors.New("fixture de exemplo rejeitada")
	failedFixture := func(context.Context, orm.Queryer) error { return setupErr }
	err = testsuite.WithFixtures(t.Context(), db, []testsuite.Fixture{suiteArticle, failedFixture}, func(context.Context, orm.Queryer) error {
		t.Error("executou o caso após erro de preparação")
		return nil
	})
	if !errors.Is(err, setupErr) {
		t.Fatalf("preparação: %v", err)
	}
	assertFixtureAbsent(t, db)

	t.Setenv("VEREDA_CATALOG_ATTEMPTS", "1")
	err = testsuite.WithFixtures(t.Context(), db, []testsuite.Fixture{suiteArticle}, func(_ context.Context, conn orm.Queryer) error {
		_, err := buildRoutes(conn, orm.SQLite, false, slog.Default())
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "aquecido") {
		t.Fatalf("inicialização: %v", err)
	}
	assertFixtureAbsent(t, db)
}

func TestSuitePrazoETransacao(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err = testsuite.WithFixtures(ctx, db, []testsuite.Fixture{suiteArticle}, func(ctx context.Context, _ orm.Queryer) error {
		<-ctx.Done()
		return nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("prazo da fixture: %v", err)
	}
	assertFixtureAbsent(t, db)
}

func TestSuiteCapturaCommitLogEMensagem(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	logs := &testsuite.Logs{}
	client := testsuite.NewBrowser(t, routesWithDiagnostics(db, orm.SQLite, true, logs.Logger(nil)))
	resp := suiteRequest(t, t.Context(), client, http.MethodGet, "/diagnostics/domain", "", nil)
	resp.AssertStatus(t, http.StatusConflict)
	resp.AssertContentType(t, "application/json")
	var responseError map[string]string
	resp.DecodeJSON(t, &responseError)
	if responseError["error"] != "A revisão já foi encerrada." {
		t.Fatal(responseError)
	}
	entries, err := logs.Entries()
	if err != nil || len(entries) != 1 || entries[0]["request_id"] != resp.Header.Get("X-Request-ID") {
		t.Fatalf("logs capturados: %v, %v", entries, err)
	}

	// Este caso usa um banco descartável sem transação externa para que o
	// evento só ocorra depois de um commit real.
	articles := table.NewArticles(db, orm.SQLite)
	articles.Events = &orm.TableEvents[entity.Article]{}
	writes := &articles.Events.Writes
	committed := testsuite.Watch(t, writes, orm.AfterCommit, func(e orm.WriteEvent[entity.Article]) int64 {
		return e.Record.ID
	})
	type mail struct{ To, Subject string }
	outbox := &testsuite.Mailbox[mail]{}
	writes.On(orm.AfterCommit, 10, func(ctx context.Context, e *event.Event[orm.WriteEvent[entity.Article]]) error {
		record, err := articles.Find().OneBy(ctx, "id", e.Data.Record.ID)
		if err != nil {
			return err
		}
		return outbox.Send(ctx, mail{"lia@example.org", record.Title})
	})
	value := entity.Article{Title: "Pauta confirmada para a suíte", UserID: 7}
	if err := articles.Save(t.Context(), &value); err != nil {
		t.Fatal(err)
	}
	committed.Assert(t, value.ID)
	outbox.Assert(t, mail{"lia@example.org", value.Title})
}

func assertFixtureAbsent(t *testing.T, db *sql.DB) {
	t.Helper()
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM articles WHERE id = 55").Scan(&count); err != nil || count != 0 {
		t.Fatalf("limpeza da fixture: %d linhas, %v", count, err)
	}
}

func suiteSignIn(t *testing.T, ctx context.Context, client *testsuite.Browser) {
	t.Helper()
	const path = "/users/login"
	page := suiteRequest(t, ctx, client, http.MethodGet, path, "", nil)
	values := url.Values{"email": {"lia@example.org"}, "password": {labPassword}}
	for _, match := range hiddenToken.FindAllSubmatch(page.Body, -1) {
		values.Set(string(match[1]), string(match[2]))
	}
	login := suiteRequest(t, ctx, client, http.MethodPost, path, "application/x-www-form-urlencoded", strings.NewReader(values.Encode()))
	login.AssertStatus(t, http.StatusFound)
	if cookie, ok := client.Cookie("/", "vereda_session"); !ok || cookie == "" {
		t.Fatal("login não estabeleceu a sessão")
	}
}

func suiteRequest(t *testing.T, ctx context.Context, client *testsuite.Browser, method, path, contentType string, body *strings.Reader) testsuite.Response {
	t.Helper()
	headers := http.Header{"Accept": {"application/json"}}
	if contentType != "" {
		headers.Set("Content-Type", contentType)
	}
	if body == nil {
		body = strings.NewReader("")
	}
	response, err := client.Do(ctx, method, path, headers, body)
	if err != nil {
		t.Fatal(err)
	}
	return response
}
