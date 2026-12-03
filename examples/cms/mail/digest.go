// Package mail reúne os e-mails do CMS, como o CatalogMailer da referência
// CakePHP. Os templates ficam em templates/email e templates/layout/email,
// na mesma estrutura do Cake.
package mail

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/mailer"
)

//go:embed templates
var templates embed.FS

// Article é o que o resumo mostra de cada artigo.
type Article struct {
	ID    int64
	Title string
}

// Profile monta o perfil de envio do CMS. Com CMS_SMTP_ADDR (host:porta), a
// entrega vai por SMTP, como o EmailTransport 'default' da referência; sem
// ela, a mensagem é escrita em debug, como o DebugTransport.
func Profile(debug io.Writer) *mailer.Mailer {
	dir, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	var transport mailer.Transport = mailer.Debug{W: debug}
	if addr := os.Getenv("CMS_SMTP_ADDR"); addr != "" {
		transport = mailer.SMTP{Addr: addr, Hello: "cms.localhost", Timeout: 10 * time.Second}
	}
	return &mailer.Mailer{
		Transport: transport,
		From:      mailer.Addr("cms@example.org", "Vereda CMS"),
		ReplyTo:   []mailer.Address{mailer.Addr("editores@example.org", "Editores")},
		Templates: &mailer.Templates{FS: dir},
		Layout:    "digest",
	}
}

// Digest compõe o resumo do catálogo: texto, HTML e a lista em anexo.
func Digest(profile *mailer.Mailer, to mailer.Address, cc, bcc []mailer.Address, articles []Article) (*mailer.Message, error) {
	msg := profile.New()
	msg.To = []mailer.Address{to}
	msg.Cc, msg.Bcc = cc, bcc
	msg.Subject = fmt.Sprintf("Resumo do catálogo: %d artigo(s)", len(articles))
	msg.SetHeader("X-Vereda-Digest", "catalog")
	name := to.Name
	if name == "" {
		name = to.Email
	}
	data := struct {
		Name, Subject string
		Articles      []Article
	}{name, msg.Subject, articles}
	if err := profile.Render(msg, "digest", data); err != nil {
		return nil, err
	}
	var tsv strings.Builder
	tsv.WriteString("id\ttitle\n")
	for _, a := range articles {
		fmt.Fprintf(&tsv, "%d\t%s\n", a.ID, a.Title)
	}
	msg.Attach("catalogo.tsv", "text/tab-separated-values", []byte(tsv.String()))
	return msg, nil
}
