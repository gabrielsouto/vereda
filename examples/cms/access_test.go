package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestAcessoAplicaEscopoEDecisaoComSessaoEBasic(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	recorded := &recordingDB{DB: db}
	handler := routes(recorded, orm.SQLite)
	cookies := loginCookies(t, handler)
	const root = "/api/access/articles"
	const wrong = "senha-incorreta"
	for _, tc := range []struct {
		path, basic, password string
		withCookie, insecure  bool
		status                int
		method                string
		ids                   []int64
	}{
		{root, "", "", false, false, 401, "", nil},
		{root, "", "", true, false, 200, "session", []int64{10, 30}},
		{root, "rui@example.org", labPassword, false, false, 200, "basic", []int64{20}},
		{root, "rui@example.org", labPassword, true, false, 200, "basic", []int64{20}},
		{root, "rui@example.org", wrong, true, false, 401, "", nil},
		{root, "rui@example.org", labPassword, true, true, 401, "", nil},
		{root + "/20", "", "", true, false, 403, "", nil},
		{root + "/20", "rui@example.org", labPassword, false, false, 200, "basic", []int64{20}},
		{root + "/9999", "", "", true, false, 404, "", nil},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		r.RemoteAddr = "127.0.0.1:18030"
		if tc.insecure {
			r.RemoteAddr = "192.0.2.2:18030"
		}
		if tc.basic != "" {
			r.SetBasicAuth(tc.basic, tc.password)
		}
		if tc.withCookie {
			for _, cookie := range cookies {
				r.AddCookie(cookie)
			}
		}
		recorded.queries = nil
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s: HTTP %d %s, esperava %d", tc.path, w.Code, w.Body, tc.status)
		}
		if tc.status == 401 && w.Header().Get("WWW-Authenticate") != `Basic realm="Vereda CMS"` {
			t.Fatalf("desafio de autenticação ausente: %v", w.Header())
		}
		if tc.status != 200 {
			continue
		}
		var list accessArticles
		if tc.path == root {
			if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(recorded.queries, func(sql string) bool { return strings.Contains(sql, "articles.user_id = ") }) {
				t.Fatalf("listagem sem predicado de autoria: %v", recorded.queries)
			}
		} else {
			var entry accessArticle
			if err := json.Unmarshal(w.Body.Bytes(), &entry); err != nil {
				t.Fatal(err)
			}
			if entry.Method != tc.method || entry.Article.ID != tc.ids[0] {
				t.Fatalf("detalhe inesperado: %+v", entry)
			}
			continue
		}
		var ids []int64
		for _, article := range list.Articles {
			ids = append(ids, article.ID)
		}
		if !slices.Equal(ids, tc.ids) || list.Method != tc.method {
			t.Fatalf("listagem inesperada: %q %v", list.Method, ids)
		}
	}
}
