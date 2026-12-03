package mailer_test

import (
	"bytes"
	"context"
	"errors"
	"net/textproto"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gabrielsouto/vereda/mailer"
	"github.com/gabrielsouto/vereda/mailer/smtptest"
)

var templates = fstest.MapFS{
	"email/text/digest.txt":          {Data: []byte("Olá, {{.Name}}.\n{{range .Items}}- {{.}}\n{{end}}")},
	"email/html/digest.html":         {Data: []byte("<p>Olá, {{.Name}}.</p><ul>{{range .Items}}<li>{{.}}</li>{{end}}</ul>")},
	"layout/email/text/default.txt":  {Data: []byte("{{template \"content\" .}}-- \nVereda\n")},
	"layout/email/html/default.html": {Data: []byte("<html><body>{{template \"content\" .}}<hr></body></html>")},
	"email/html/only.html":           {Data: []byte("<b>{{.}}</b>")},
}

type digest struct {
	Name  string
	Items []string
}

func profile(t mailer.Transport) *mailer.Mailer {
	return &mailer.Mailer{
		Transport: t,
		From:      mailer.Addr("cms@example.org", "Vereda CMS"),
		ReplyTo:   []mailer.Address{mailer.Addr("editores@example.org", "Editores")},
		Headers:   map[string]string{"X-Mailer": "Vereda"},
		Templates: &mailer.Templates{FS: templates},
		Layout:    "default",
		Now:       func() time.Time { return time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC) },
	}
}

func compose(t *testing.T, m *mailer.Mailer) *mailer.Message {
	t.Helper()
	msg := m.New()
	msg.To = []mailer.Address{mailer.Addr("lia@example.org", "Lia Souza")}
	msg.Cc = []mailer.Address{mailer.Addr("rui@example.org", "")}
	msg.Bcc = []mailer.Address{mailer.Addr("arquivo@example.org", "")}
	msg.Subject = "Resumo do catálogo: 2 artigo(s)"
	msg.SetHeader("x-vereda-digest", "catalog")
	if err := m.Render(msg, "digest", digest{Name: "Lia", Items: []string{"Pauta & <ruído>", "Água"}}); err != nil {
		t.Fatal(err)
	}
	msg.Attach("catálogo.tsv", "text/tab-separated-values", []byte("id\ttitle\n1\tPauta\n"))
	msg.Attachments = append(msg.Attachments, mailer.Attachment{Name: "logo.png", ContentType: "image/png", Data: []byte{0x89, 'P', 'N', 'G', 0, 1, 2}, ContentID: "logo"})
	return msg
}

func TestTransporteDeTesteRecebeAMensagemComposta(t *testing.T) {
	memory := &mailer.Memory{}
	m := profile(memory)
	msg := compose(t, m)
	if err := m.Send(t.Context(), msg); err != nil {
		t.Fatal(err)
	}
	sent := memory.Messages()
	if len(sent) != 1 {
		t.Fatalf("%d mensagens", len(sent))
	}
	got := sent[0]
	if got.MessageID == "" || !strings.HasSuffix(got.MessageID, "@example.org>") || !got.Date.Equal(m.Now()) {
		t.Fatalf("Message-ID %q, Date %v", got.MessageID, got.Date)
	}
	if got.Text != "Olá, Lia.\n- Pauta & <ruído>\n- Água\n-- \nVereda\n" {
		t.Fatalf("texto %q", got.Text)
	}
	if got.HTML != "<html><body><p>Olá, Lia.</p><ul><li>Pauta &amp; &lt;ruído&gt;</li><li>Água</li></ul><hr></body></html>" {
		t.Fatalf("HTML %q", got.HTML)
	}
	if !slices.Equal(got.Recipients(), []string{"lia@example.org", "rui@example.org", "arquivo@example.org"}) {
		t.Fatalf("destinatários %v", got.Recipients())
	}

	// A mensagem serializada volta igual pelo Parse, sem o Bcc nos cabeçalhos.
	raw, err := got.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("arquivo@example.org")) || !bytes.Contains(raw, []byte("\r\nMIME-Version: 1.0\r\n")) {
		t.Fatalf("cabeçalhos inesperados:\n%s", raw)
	}
	back, err := mailer.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if back.Subject != msg.Subject || back.From != msg.From || !slices.Equal(back.To, msg.To) || !slices.Equal(back.Cc, msg.Cc) ||
		!slices.Equal(back.ReplyTo, msg.ReplyTo) || back.Text != msg.Text || back.HTML != msg.HTML {
		t.Fatalf("ida e volta divergiu:\n%+v\n%+v", back, msg)
	}
	if back.Headers["X-Vereda-Digest"] != "catalog" || back.Headers["X-Mailer"] != "Vereda" {
		t.Fatalf("cabeçalhos %v", back.Headers)
	}
	if len(back.Attachments) != 2 {
		t.Fatalf("anexos %+v", back.Attachments)
	}
	for _, want := range msg.Attachments {
		// O anexo embutido vem antes, dentro de multipart/related.
		i := slices.IndexFunc(back.Attachments, func(a mailer.Attachment) bool { return a.Name == want.Name })
		if i < 0 {
			t.Fatalf("faltou o anexo %s", want.Name)
		}
		if got := back.Attachments[i]; got.Name != want.Name || got.ContentType != want.ContentType || !bytes.Equal(got.Data, want.Data) || got.ContentID != want.ContentID {
			t.Fatalf("anexo %+v, esperava %+v", got, want)
		}
	}
	for _, structure := range []string{"multipart/mixed", "multipart/alternative", "multipart/related", "Content-Disposition: inline", "Content-ID: <logo>"} {
		if !bytes.Contains(raw, []byte(structure)) {
			t.Errorf("faltou %q na estrutura MIME", structure)
		}
	}
}

func TestFormatosELayout(t *testing.T) {
	tpl := &mailer.Templates{FS: templates}
	text, html, err := tpl.Render("", "only", "x")
	if err != nil || text != "" || html != "<b>x</b>" {
		t.Fatalf("só HTML: %q %q %v", text, html, err)
	}
	if _, _, err := tpl.Render("", "missing", nil); err == nil {
		t.Fatal("template ausente deveria falhar")
	}
	if _, _, err := tpl.Render("ausente", "digest", digest{}); err == nil {
		t.Fatal("layout ausente deveria falhar")
	}
	msg := &mailer.Message{From: mailer.Addr("a@example.org", ""), To: []mailer.Address{mailer.Addr("b@example.org", "")}, Text: "só texto\n"}
	raw, err := msg.Bytes()
	if err != nil || bytes.Contains(raw, []byte("multipart")) || !bytes.Contains(raw, []byte("Content-Type: text/plain; charset=utf-8")) {
		t.Fatalf("mensagem só de texto:\n%s (%v)", raw, err)
	}
}

func TestValidacao(t *testing.T) {
	base := func() *mailer.Message {
		return &mailer.Message{From: mailer.Addr("a@example.org", ""), To: []mailer.Address{mailer.Addr("b@example.org", "")}, Text: "x"}
	}
	cases := map[string]func(*mailer.Message){
		"assunto com quebra":   func(m *mailer.Message) { m.Subject = "Oi\r\nBcc: alvo@example.org" },
		"cabeçalho com quebra": func(m *mailer.Message) { m.SetHeader("X-Teste", "a\nb") },
		"cabeçalho reservado":  func(m *mailer.Message) { m.SetHeader("bcc", "alvo@example.org") },
		"nome com quebra":      func(m *mailer.Message) { m.To[0].Name = "Lia\r\nBcc: x" },
		"endereço inválido":    func(m *mailer.Message) { m.To[0].Email = "não é endereço" },
		"sem destinatários":    func(m *mailer.Message) { m.To = nil },
		"sem corpo":            func(m *mailer.Message) { m.Text = "" },
	}
	for name, change := range cases {
		m := base()
		change(m)
		if err := m.Validate(); err == nil {
			t.Errorf("%s: deveria falhar", name)
		}
	}
	if err := base().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestFalhaDoTransporteVoltaAoChamador(t *testing.T) {
	boom := errors.New("caixa cheia")
	memory := &mailer.Memory{Err: boom}
	m := profile(memory)
	if err := m.Send(t.Context(), compose(t, m)); !errors.Is(err, boom) || len(memory.Messages()) != 0 {
		t.Fatalf("erro %v, %d mensagens", err, len(memory.Messages()))
	}
	var out bytes.Buffer
	m.Transport = mailer.Debug{W: &out}
	if err := m.Send(t.Context(), compose(t, m)); err != nil || !strings.Contains(out.String(), "Subject: =?utf-8?q?Resumo_do_cat=C3=A1logo") {
		t.Fatalf("debug: %v\n%s", err, out.String())
	}
}

func TestEntregaSMTPNoServidorDeLaboratorio(t *testing.T) {
	server := &smtptest.Server{Reject: func(rcpt string) bool { return strings.HasPrefix(rcpt, "recusar") }}
	if err := server.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	m := profile(mailer.SMTP{Addr: server.Addr(), Hello: "cms.localhost", Timeout: 5 * time.Second})
	msg := compose(t, m)
	// Uma linha começando com ponto exige dot-stuffing no DATA.
	msg.Text += ".linha com ponto\n"
	if err := m.Send(t.Context(), msg); err != nil {
		t.Fatal(err)
	}
	delivery, err := server.Last()
	if err != nil {
		t.Fatal(err)
	}
	if delivery.From != "cms@example.org" || !slices.Equal(delivery.To, msg.Recipients()) {
		t.Fatalf("envelope %s", delivery)
	}
	back, err := mailer.Parse(delivery.Data)
	if err != nil {
		t.Fatal(err)
	}
	if back.Text != msg.Text || back.HTML != msg.HTML || len(back.Attachments) != 2 || back.Subject != msg.Subject {
		t.Fatalf("entrega divergiu:\n%+v", back)
	}

	failed := compose(t, m)
	failed.Cc = append(failed.Cc, mailer.Addr("recusar@example.org", ""))
	err = m.Send(t.Context(), failed)
	var rejected *mailer.RecipientError
	var protocol *textproto.Error
	if !errors.As(err, &rejected) || rejected.Address != "recusar@example.org" || !errors.As(err, &protocol) || protocol.Code != 550 {
		t.Fatalf("esperava recusa 550, recebi %v", err)
	}
	if len(server.Deliveries()) != 1 {
		t.Fatalf("a mensagem recusada não deveria ser entregue: %d", len(server.Deliveries()))
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := m.Send(ctx, compose(t, m)); !errors.Is(err, context.Canceled) {
		t.Fatalf("contexto cancelado: %v", err)
	}
	m.Transport = mailer.SMTP{Addr: server.Addr(), RequireTLS: true, Timeout: time.Second}
	if err := m.Send(t.Context(), compose(t, m)); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("RequireTLS: %v", err)
	}
}
