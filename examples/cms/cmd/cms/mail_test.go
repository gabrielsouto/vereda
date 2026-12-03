package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/mailer"
	"github.com/gabrielsouto/vereda/mailer/smtptest"
)

func TestResumoDoCatalogoPorSMTP(t *testing.T) {
	t.Setenv("CMS_SQLSERVER_DSN", "")
	t.Setenv("CMS_MYSQL_DSN", "")
	server := &smtptest.Server{Reject: func(rcpt string) bool { return strings.HasPrefix(rcpt, "recusar") }}
	if err := server.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	t.Setenv("CMS_SMTP_ADDR", server.Addr())
	program, err := newProgram()
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := program.Execute(t.Context(), args, console.Streams{In: strings.NewReader(""), Out: &out, Err: &errs})
		return code, out.String(), errs.String()
	}

	code, out, errs := run("mail", "digest", "lia@example.org", "--name", "Lia Souza", "--cc", "rui@example.org", "--bcc", "arquivo@example.org")
	if code != console.ExitOK || out != "sent 3 recipient(s)\n" {
		t.Fatalf("código %d, saída %q, erro %q", code, out, errs)
	}
	delivery, err := server.Last()
	if err != nil {
		t.Fatal(err)
	}
	if delivery.From != "cms@example.org" || !slices.Equal(delivery.To, []string{"lia@example.org", "rui@example.org", "arquivo@example.org"}) {
		t.Fatalf("envelope %s", delivery)
	}
	msg, err := mailer.Parse(delivery.Data)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Subject != "Resumo do catálogo: 3 artigo(s)" || msg.To[0] != mailer.Addr("lia@example.org", "Lia Souza") ||
		len(msg.Cc) != 1 || msg.Headers["X-Vereda-Digest"] != "catalog" || bytes.Contains(delivery.Data, []byte("arquivo@")) {
		t.Fatalf("cabeçalhos inesperados: %+v", msg)
	}
	wantText := "Olá, Lia Souza.\n\nO catálogo tem 3 artigo(s):\n- #10 Primeira pauta\n- #20 Mapa da feira\n- #30 Notas de campo\n\nA lista completa segue em anexo.\n\n-- \nVereda CMS\n"
	if msg.Text != wantText {
		t.Fatalf("texto %q", msg.Text)
	}
	if !strings.Contains(msg.HTML, "<li>#20 Mapa da feira</li>") || !strings.Contains(msg.HTML, "<title>Resumo do catálogo: 3 artigo(s)</title>") {
		t.Fatalf("HTML %q", msg.HTML)
	}
	if len(msg.Attachments) != 1 || msg.Attachments[0].Name != "catalogo.tsv" ||
		string(msg.Attachments[0].Data) != "id\ttitle\n10\tPrimeira pauta\n20\tMapa da feira\n30\tNotas de campo\n" {
		t.Fatalf("anexo %+v", msg.Attachments)
	}

	code, out, errs = run("mail", "digest", "recusar@example.org")
	if code == console.ExitOK || out != "" || !strings.Contains(errs, "550") || len(server.Deliveries()) != 1 {
		t.Fatalf("a recusa deveria voltar ao chamador: código %d, saída %q, erro %q", code, out, errs)
	}
}
