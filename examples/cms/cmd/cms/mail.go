package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	"github.com/gabrielsouto/vereda/examples/cms/mail"
	"github.com/gabrielsouto/vereda/examples/cms/model/table"
	"github.com/gabrielsouto/vereda/mailer"
)

// mail digest envia o resumo do catálogo, como o MailDigestCommand da
// referência. A falha do transporte volta como erro do comando.
func registerMail(app *console.Program) error {
	return app.Register(console.Command{
		Name: "mail digest", Summary: "Envia o resumo do catálogo por e-mail.",
		Arguments: []console.Argument{{Name: "to", Help: "Destinatário", Required: true}},
		Options: []console.Option{
			{Name: "name", Help: "Nome do destinatário"},
			{Name: "cc", Help: "Cópias, separadas por vírgula"},
			{Name: "bcc", Help: "Cópias ocultas, separadas por vírgula"},
		},
		Run: digest,
	})
}

func digest(ctx context.Context, invocation *console.Invocation) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := data.Open(ctx)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	rows, err := table.NewArticles(db.Queries, db.Dialect).Find().OrderByID().All(ctx)
	if err != nil {
		return err
	}
	articles := make([]mail.Article, len(rows))
	for i, row := range rows {
		articles[i] = mail.Article{ID: row.ID, Title: row.Title}
	}
	list := func(option string) []mailer.Address {
		var out []mailer.Address
		for _, email := range strings.Split(invocation.Option(option), ",") {
			if email = strings.TrimSpace(email); email != "" {
				out = append(out, mailer.Addr(email, ""))
			}
		}
		return out
	}
	profile := mail.Profile(invocation.Out())
	to := mailer.Addr(invocation.Argument("to"), invocation.Option("name"))
	msg, err := mail.Digest(profile, to, list("cc"), list("bcc"), articles)
	if err != nil {
		return err
	}
	if err := profile.Send(ctx, msg); err != nil {
		return fmt.Errorf("envio do resumo: %w", err)
	}
	_, err = fmt.Fprintf(invocation.Out(), "sent %d recipient(s)\n", len(msg.Recipients()))
	return err
}
