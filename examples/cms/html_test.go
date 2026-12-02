package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

// Trechos que cada página precisa conter, na ordem, depois de juntar os espaços.
func TestArticlesHTML(t *testing.T) {
	tests := []struct {
		name   string
		target string
		status int
		want   []string
	}{
		{"índice", "/articles", 200, []string{
			`<title>Artigos · CMS</title>`,
			`<td><a href="/articles/primeira-pauta">Primeira pauta</a></td> <td>lia@example.org</td>`,
			`<td><a href="/articles/notas-de-campo">Notas de campo</a></td>`,
			`<ul class="pagination"><li class="prev disabled"><a>« Anterior</a></li><li class="next disabled"><a>Próxima »</a></li> </ul>`,
			`<p>Página 1 de 1, 3 artigos no total</p>`,
		}},
		{"segunda página com limite", "/articles?page=2&limit=1", 200, []string{
			`<a href="/articles/mapa-da-feira">Mapa da feira</a>`,
			`<li class="prev"><a rel="prev" href="/articles?limit=1">« Anterior</a></li>`,
			`<li><a href="/articles?limit=1">1</a></li><li class="active"><a href="">2</a></li><li><a href="/articles?page=3&amp;limit=1">3</a></li>`,
			`<li class="next"><a rel="next" href="/articles?page=3&amp;limit=1">Próxima »</a></li>`,
			`<p>Página 2 de 3, 3 artigos no total</p>`,
		}},
		{"artigo", "/articles/mapa-da-feira", 200, []string{
			`<title>Mapa da feira · CMS</title>`,
			`<h1>Mapa da feira</h1> <p>Por rui@example.org</p> <p>Tags: <a href="/articles/tagged/feira">feira</a></p> <p><a href="/articles">Voltar para a lista</a></p>`,
		}},
		{"artigo ligado à tag", "/tags/view/1", 200, []string{
			`href="/articles/primeira-pauta">Ver</a>`,
			`href="/articles/edit/primeira-pauta">Editar</a>`,
			`action="/articles/delete/primeira-pauta"`,
		}},
		{"artigo inexistente", "/articles/sem-artigo", 404, []string{
			`<title>Recurso não encontrado · CMS</title>`, `<h1>Recurso não encontrado</h1>`,
		}},
		{"página além da última", "/articles?page=9", 404, []string{`<h1>Recurso não encontrado</h1>`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := demoDB(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
			routes(db, orm.SQLite).ServeHTTP(w, req)
			if w.Code != tt.status || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
				t.Fatalf("resposta HTTP inesperada: %d %v", w.Code, w.Header())
			}
			body := strings.Join(strings.Fields(w.Body.String()), " ")
			body = strings.ReplaceAll(body, "> <li", "><li") // ignora a quebra de linha entre os itens da lista
			rest := body
			for _, part := range tt.want {
				i := strings.Index(rest, part)
				if i < 0 {
					t.Fatalf("faltou %q em:\n%s", part, body)
				}
				rest = rest[i+len(part):]
			}
		})
	}
}

func TestArticlesHTMLEscapa(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.ExecContext(t.Context(), `INSERT INTO articles (id, title, slug, user_id) VALUES (40, '<script>alert("x")</script> & ''aspas''', 'teste xss', 9)`)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/articles", "/articles/teste%20xss"} {
		w := httptest.NewRecorder()
		routes(db, orm.SQLite).ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		body := w.Body.String()
		if w.Code != 200 || strings.Contains(body, "<script>") ||
			!strings.Contains(body, `&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt; &amp; &#39;aspas&#39;`) {
			t.Fatalf("%s sem escape: %d\n%s", target, w.Code, body)
		}
		if target == "/articles" && !strings.Contains(body, `href="/articles/teste%20xss"`) {
			t.Fatalf("link sem codificação de URL:\n%s", body)
		}
	}
}
