package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/examples/cms/model/entity"
	"github.com/gabrielsouto/vereda/orm"
)

// Registra chamadas do handler e delega cada consulta ao banco real do teste.
// DB é um campo, e não embutido, para não expor BeginTx: sem transação, todo
// comando passa por aqui e pode ser contado.
type recordingDB struct {
	DB      *sql.DB
	queries []string
	args    [][]any
}

func (db *recordingDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	db.queries = append(db.queries, query)
	db.args = append(db.args, args)
	return db.DB.QueryContext(ctx, query, args...)
}

func (db *recordingDB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	db.queries = append(db.queries, query)
	db.args = append(db.args, args)
	return db.DB.ExecContext(ctx, query, args...)
}

// jsonRequest pede JSON, como um cliente de API; sem Accept, o CMS responde HTML.
func jsonRequest(target string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Accept", "application/json")
	return req
}

func TestArticlesAdd(t *testing.T) {
	const (
		required = `"_required":"Campo obrigatório"`
		// O autor é a usuária logada (lia, 7); o user_id 9 do corpo é ignorado.
		created = `{"id":31,"title":"Roteiro da Água","user_id":7,"user":{"id":7,"email":"lia@example.org"},"tags":[]}`
	)
	tests := []struct {
		name     string
		body     string
		closed   bool
		status   int
		want     string
		location string
		queries  int // inclui a leitura do usuário da sessão
	}{
		{"criado, ignorando id, slug e user_id do corpo", `{"id":1,"slug":"outro","title":"Roteiro da Água","user_id":9}`, false, 201, created, "/articles/roteiro-da-agua", 7},
		{"sem campos", `{}`, false, 422, `{"errors":{"title":{` + required + `}}}`, "", 1},
		{"título vazio", `{"title":""}`, false, 422, `{"errors":{"title":{"_empty":"Informe o título"}}}`, "", 1},
		{"título curto", `{"title":"Nota"}`, false, 422, `{"errors":{"title":{"minLength":"O título precisa de pelo menos 10 caracteres"}}}`, "", 1},
		{"título longo", `{"title":"` + strings.Repeat("á", 201) + `"}`, false, 422, `{"errors":{"title":{"maxLength":"O título pode ter no máximo 200 caracteres"}}}`, "", 1},
		{"tipo errado", `{"title":["x"]}`, false, 422, `{"errors":{"title":{"scalar":"Informe um texto"}}}`, "", 1},
		{"slug repetido", `{"title":"Mapa da Feira!"}`, false, 422, `{"errors":{"slug":{"_isUnique":"Já existe um artigo com este slug"}}}`, "", 3},
		{"JSON inválido", `{"title":`, false, 400, `{"error":"JSON inválido"}`, "", 1},
		{"banco indisponível", `{"title":"Roteiro da Água"}`, true, 500, "Erro interno\n", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := demoDB(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			cookies := loginAs(t, routes(db, orm.SQLite), "lia@example.org")
			if tt.closed {
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
			}
			recorded := &recordingDB{DB: db}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(tt.body))
			authed(routes(recorded, orm.SQLite), cookies).ServeHTTP(w, req)
			if w.Code != tt.status || w.Body.String() != tt.want {
				t.Fatalf("resposta HTTP inesperada: %d %v %s", w.Code, w.Header(), w.Body)
			}
			if !tt.closed && w.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("tipo inesperado: %v", w.Header())
			}
			if got := w.Header().Get("Location"); got != tt.location {
				t.Fatalf("Location = %q, esperava %q", got, tt.location)
			}
			if len(recorded.queries) != tt.queries {
				t.Fatalf("esperava %d comandos SQL: %q", tt.queries, recorded.queries)
			}
			for _, q := range recorded.queries {
				t.Log(q)
			}
		})
	}
}

// Sem sessão, a API manda para o login, como o unauthenticatedRedirect do Cake.
func TestArticlesAddSemLogin(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	w := httptest.NewRecorder()
	routes(db, orm.SQLite).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(`{"title":"Roteiro da Água"}`)))
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/users/login" {
		t.Fatalf("POST sem login: %d %v", w.Code, w.Header())
	}
}

func TestArticlesAddDepoisLista(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	handler := routes(db, orm.SQLite)
	handler = authed(handler, loginAs(t, handler, "lia@example.org"))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(`{"title":"Diário de bordo"}`)))
	if w.Code != http.StatusCreated || w.Header().Get("Location") != "/articles/diario-de-bordo" {
		t.Fatalf("POST: %d %v %s", w.Code, w.Header(), w.Body)
	}
	location := w.Header().Get("Location")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, jsonRequest(location))
	want := `{"id":31,"title":"Diário de bordo","user_id":7,"user":{"id":7,"email":"lia@example.org"},"tags":[]}`
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatalf("GET depois do POST: %d %s", w.Code, w.Body)
	}
}

func TestArticlesView(t *testing.T) {
	tests := []struct {
		name   string
		slug   string
		closed bool
		status int
		want   string
	}{
		{"com autor", "mapa-da-feira", false, 200, `{"id":20,"title":"Mapa da feira","user_id":9,"user":{"id":9,"email":"rui@example.org"},"tags":[{"id":3,"title":"feira"}]}`},
		{"slug inexistente", "sem-artigo", false, 404, `{"error":"Recurso não encontrado"}`},
		{"slug com apóstrofo", "roteiro-d'agua", false, 404, `{"error":"Recurso não encontrado"}`},
		{"banco indisponível", "mapa-da-feira", true, 500, `{"error":"Erro interno"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := demoDB(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			if tt.closed {
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
			}
			recorded := &recordingDB{DB: db}
			w := httptest.NewRecorder()
			req := jsonRequest("/articles/" + url.PathEscape(tt.slug))
			routes(recorded, orm.SQLite).ServeHTTP(w, req)
			if w.Code != tt.status || w.Header().Get("Content-Type") != "application/json" || w.Body.String() != tt.want {
				t.Fatalf("resposta HTTP inesperada: %d %v %s", w.Code, w.Header(), w.Body)
			}
			if len(recorded.queries) < 1 || !strings.Contains(recorded.queries[0], "WHERE articles.slug = @lookup") {
				t.Fatalf("esperava uma consulta por slug: %v", recorded.queries)
			}
			if !reflect.DeepEqual(recorded.args[0], []any{sql.Named("lookup", tt.slug)}) {
				t.Fatalf("parâmetros inesperados: %v", recorded.args)
			}
		})
	}
}

func TestArticlesIndex(t *testing.T) {
	// Campos na ordem de orm.Paging: count, totalCount, perPage, pageCount,
	// currentPage, requestedPage, start, end, hasPrevPage, hasNextPage.
	pg := func(c, total, per, pages, cur, req, start, end int, prev, next bool) orm.Paging {
		return orm.Paging{Count: c, TotalCount: total, PerPage: per, PageCount: pages, CurrentPage: cur,
			RequestedPage: req, Start: start, End: end, HasPrevPage: prev, HasNextPage: next}
	}
	tests := []struct {
		name    string
		query   string
		empty   bool
		status  int
		ids     []int64
		paging  orm.Paging
		queries int
	}{
		{"padrão", "", false, 200, []int64{10, 20, 30}, pg(3, 3, 20, 1, 1, 1, 1, 3, false, false), 2},
		{"primeira página", "?limit=2", false, 200, []int64{10, 20}, pg(2, 3, 2, 2, 1, 1, 1, 2, false, true), 2},
		{"segunda página", "?limit=2&page=2", false, 200, []int64{30}, pg(1, 3, 2, 2, 2, 2, 3, 3, true, false), 2},
		{"valores como (int) do PHP", "?page=2abc&limit=%201", false, 200, []int64{20}, pg(1, 3, 1, 3, 2, 2, 2, 2, true, true), 2},
		{"página e limite inválidos", "?page=abc&limit=0", false, 200, []int64{10}, pg(1, 3, 1, 3, 1, 1, 1, 1, false, true), 2},
		{"limite acima do máximo", "?limit=500", false, 200, []int64{10, 20, 30}, pg(3, 3, 100, 1, 1, 1, 1, 3, false, false), 2},
		{"página além da última", "?limit=2&page=3", false, 404, nil, orm.Paging{}, 2},
		{"página gigante", "?page=99999999999999999999", false, 404, nil, orm.Paging{}, 1},
		{"lista vazia", "", true, 200, []int64{}, pg(0, 0, 20, 1, 1, 1, 0, 0, false, false), 2},
		{"lista vazia, página 2", "?page=2", true, 404, nil, orm.Paging{}, 2},
		{"autor, segunda página", "?author=lia%40example.org&limit=1&page=2", false, 200, []int64{30}, pg(1, 2, 1, 2, 2, 2, 2, 2, true, false), 2},
		{"tag e autor", "?tag=go&author=lia%40example.org&limit=1", false, 200, []int64{10}, pg(1, 1, 1, 1, 1, 1, 1, 1, false, false), 2},
		{"tag e autor sem interseção", "?tag=go&author=rui%40example.org", false, 200, []int64{}, pg(0, 0, 20, 1, 1, 1, 0, 0, false, false), 2},
		{"sem tags por autor", "?tag=&author=lia%40example.org", false, 200, []int64{30}, pg(1, 1, 20, 1, 1, 1, 1, 1, false, false), 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			db, err := demoDB(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			if tt.empty {
				if _, err := db.ExecContext(ctx, "DELETE FROM articles"); err != nil {
					t.Fatal(err)
				}
			}
			recorded := &recordingDB{DB: db}
			w := httptest.NewRecorder()
			routes(recorded, orm.SQLite).ServeHTTP(w, jsonRequest("/articles"+tt.query))
			if w.Code != tt.status || w.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("resposta HTTP inesperada: %d %v %s", w.Code, w.Header(), w.Body)
			}
			if len(recorded.queries) != tt.queries {
				t.Fatalf("esperava %d consultas: %q", tt.queries, recorded.queries)
			}
			if tt.queries == 2 {
				order := " ORDER BY articles.id ASC LIMIT @limit OFFSET @offset"
				_, from, found := strings.Cut(recorded.queries[0], " FROM ")
				if !found || !strings.HasSuffix(from, order) ||
					recorded.queries[1] != "SELECT COUNT(*) FROM "+strings.TrimSuffix(from, order) {
					t.Fatalf("consultas inesperadas: %q", recorded.queries)
				}
			}
			if tt.status != http.StatusOK {
				if w.Body.String() != `{"error":"Recurso não encontrado"}` {
					t.Fatalf("corpo inesperado: %s", w.Body)
				}
				return
			}
			var got struct {
				Articles []entity.Article `json:"articles"`
				Paging   orm.Paging       `json:"paging"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			ids := make([]int64, 0, len(got.Articles))
			for _, a := range got.Articles {
				if a.User == nil || a.User.ID != a.UserID {
					t.Fatalf("artigo sem autor: %s", w.Body)
				}
				ids = append(ids, a.ID)
			}
			if !reflect.DeepEqual(ids, tt.ids) || got.Paging != tt.paging {
				t.Fatalf("página inesperada: %s", w.Body)
			}
			for _, q := range recorded.queries {
				t.Log(q)
			}
		})
	}
}
