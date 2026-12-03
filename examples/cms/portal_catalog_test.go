package main

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/orm"
)

func TestPortalCatalogApresentaFormatosEAtivosSobBase(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const title = "Pauta <em>&</em>"
	const label = `<em title="teste">A & B</em>`
	if _, err := db.ExecContext(t.Context(), "UPDATE articles SET title = ? WHERE id = 10", title); err != nil {
		t.Fatal(err)
	}
	handler := routes(db, orm.SQLite)
	get := func(path, accept string, status int, mediaType string) string {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status || !strings.HasPrefix(w.Header().Get("Content-Type"), mediaType) {
			t.Fatalf("%s: HTTP %d, %s, %s", path, w.Code, w.Header().Get("Content-Type"), w.Body)
		}
		return w.Body.String()
	}
	const base = "/portal/catalogo"
	query := "?" + url.Values{"label": {label}}.Encode()
	body := get(base+"/10"+query, "application/json", 200, "text/html")
	for _, want := range []string{
		`href="/portal/assets/catalog.css"`,
		`<nav aria-label="Localização">`,
		`href="/portal/catalogo?origem=leitura&#43;%26&#43;pesquisa"`,
		`<li aria-current="page">Pauta &lt;em&gt;&amp;&lt;/em&gt;</li>`,
		`&lt;em title=&#34;teste&#34;&gt;A &amp; B&lt;/em&gt;`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("fragmento ausente %q em %s", want, body)
		}
	}
	if home := get(base, "text/html", 200, "text/html"); !strings.Contains(home, `href="/portal/catalogo/10"`) {
		t.Fatalf("link do catálogo ausente: %s", home)
	}
	get("/portal/assets/catalog.css", "*/*", 200, "text/css")
	get("/assets/catalog.css", "*/*", 404, "text/plain")
	for _, tc := range []struct {
		ext, media string
		decode     func([]byte, any) error
	}{
		{".json", "application/json", json.Unmarshal},
		{".xml", "application/xml", xml.Unmarshal},
	} {
		var decoded portalArticle
		body := get(base+"/10"+tc.ext+query, "text/html", 200, tc.media)
		if err := tc.decode([]byte(body), &decoded); err != nil || decoded.ID != 10 || decoded.Title != title || decoded.Label != label {
			t.Errorf("%s: resposta %q, dados %+v, erro %v", tc.ext, body, decoded, err)
		}
		get(base+"/99999999"+tc.ext, "text/html", 404, tc.media)
	}
	get(base+"/99999999", "text/html", 404, "text/html")
}
