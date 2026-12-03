package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gabrielsouto/vereda/examples/cms/form"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

func TestContatoHTMLJSON(t *testing.T) {
	db, err := demoDB(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mux := routes(db, orm.SQLite)
	invalid := url.Values{"sender[name]": {"Lia <CMS>"}, "sender[email]": {"inválido"}, "message": {"Curta"}}
	w, _ := csrfPost(mux, "/contact", "/contact", invalid)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "Lia &lt;CMS&gt;") ||
		!strings.Contains(w.Body.String(), "Informe um e-mail válido") ||
		!strings.Contains(w.Body.String(), "A mensagem precisa de pelo menos 10 caracteres") ||
		!strings.Contains(w.Body.String(), ">Curta</textarea>") || strings.Contains(w.Body.String(), "contact-receipt") {
		t.Fatalf("formulário HTML inválido: %d %s", w.Code, w.Body)
	}

	w = postContactJSON(mux, `{"sender":{"name":"Lia","email":"lia@example.org"},"message":"Uma ótima revisão"}`)
	var receipt form.ContactReceipt
	if err := json.Unmarshal(w.Body.Bytes(), &receipt); w.Code != 200 || err != nil ||
		receipt != (form.ContactReceipt{Sender: form.ContactSender{Name: "Lia", Email: "lia@example.org"}, MessageChars: 17}) {
		t.Fatalf("recibo JSON: %d %s, %v", w.Code, w.Body, err)
	}
}

func TestFormularioDeContatoChamaAcaoUmaVez(t *testing.T) {
	page, err := templates.ReadFile("templates/Contacts/index.html")
	if err != nil {
		t.Fatal(err)
	}
	views, err := view.New(fstest.MapFS{
		"layout/default.html": {Data: []byte(`{{template "content" .}}`)},
		"Contacts/index.html": {Data: page},
	})
	if err != nil {
		t.Fatal(err)
	}
	contact := form.Contact(views)
	process := contact.Process
	var calls int
	contact.Process = func(ctx context.Context, in form.ContactInput) (form.ContactReceipt, error) {
		calls++
		return process(ctx, in)
	}
	handler := web.CSRF{Key: sessionKey, Skip: func(r *http.Request) bool {
		return r.Header.Get("Content-Type") == "application/json"
	}}.Middleware(contact)
	html := url.Values{"sender[name]": {"Lia"}, "sender[email]": {"lia@example.org"}, "message": {"Uma ótima revisão"}}
	invalid := postContactJSON(handler, `{"sender":{"email":"inválido"},"message":"Curta"}`)
	if invalid.Code != 422 || calls != 0 {
		t.Fatalf("envio JSON inválido: HTTP %d, chamadas %d", invalid.Code, calls)
	}
	w, _ := csrfPost(handler, "/contact", "/contact", html)
	if w.Code != 200 || calls != 1 || !strings.Contains(w.Body.String(), `id="receipt-message-chars">17<`) {
		t.Fatalf("envio HTML válido: HTTP %d, chamadas %d, corpo %s", w.Code, calls, w.Body)
	}
	w = postContactJSON(handler, `{"sender":{"name":"Lia","email":"lia@example.org"},"message":"Uma ótima revisão"}`)
	if w.Code != 200 || calls != 2 {
		t.Fatalf("envio JSON válido: HTTP %d, chamadas %d", w.Code, calls)
	}
	html.Set("message", "")
	w, _ = csrfPost(handler, "/contact", "/contact", html)
	if w.Code != 422 || calls != 2 {
		t.Fatalf("envio HTML inválido: HTTP %d, chamadas %d", w.Code, calls)
	}
}

func postContactJSON(handler http.Handler, payload string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/contact", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}
