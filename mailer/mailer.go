package mailer

import (
	"github.com/gabrielsouto/vereda/telemetry"
	"bytes"
	"context"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"io/fs"
	"maps"
	"strings"
	texttemplate "text/template"
	"time"
)

// Mailer é um perfil de envio, como a configuração 'Email' do CakePHP:
// transporte, remetente, respostas e cabeçalhos padrão, mais os templates.
type Mailer struct {
	Transport Transport
	From      Address
	To        []Address
	Cc        []Address
	Bcc       []Address
	ReplyTo   []Address
	Subject   string
	Headers   map[string]string
	Templates *Templates
	// Layout é o layout padrão dos templates; vazio dispensa layout.
	Layout string
	// Domain entra no Message-ID; o padrão é o domínio do remetente.
	Domain string
	Now    func() time.Time
}

// New devolve uma mensagem com os padrões do perfil.
func (m *Mailer) New() *Message {
	return &Message{
		From: m.From, To: append([]Address(nil), m.To...), Cc: append([]Address(nil), m.Cc...),
		Bcc: append([]Address(nil), m.Bcc...), ReplyTo: append([]Address(nil), m.ReplyTo...),
		Subject: m.Subject, Headers: maps.Clone(m.Headers),
	}
}

// Profiles reúne os perfis de e-mail da aplicação por nome.
type Profiles map[string]*Mailer

type profilesKey struct{}

// WithProfiles disponibiliza os perfis para o código que atende a requisição.
func WithProfiles(ctx context.Context, profiles Profiles) context.Context {
	return context.WithValue(ctx, profilesKey{}, profiles)
}

// FromContext obtém um perfil de e-mail configurado pela aplicação.
func FromContext(ctx context.Context, name string) (*Mailer, bool) {
	profiles, _ := ctx.Value(profilesKey{}).(Profiles)
	profile, ok := profiles[name]
	return profile, ok
}

// Render preenche o texto e o HTML da mensagem a partir do template, como
// viewBuilder()->setTemplate() com setEmailFormat('both').
func (m *Mailer) Render(msg *Message, name string, data any) error {
	if m.Templates == nil {
		return errors.New("mailer: perfil sem templates")
	}
	text, html, err := m.Templates.Render(m.Layout, name, data)
	if err != nil {
		return err
	}
	msg.Text, msg.HTML = text, html
	return nil
}

// Send completa Date e Message-ID e entrega a mensagem pelo transporte.
func (m *Mailer) Send(ctx context.Context, msg *Message) (err error) {
	finish := telemetry.Begin(ctx, telemetry.MailSend)
	defer func() { finish(telemetry.Result(err)) }()
	if m.Transport == nil {
		return errors.New("mailer: perfil sem transporte")
	}
	if msg.Date.IsZero() {
		now := time.Now
		if m.Now != nil {
			now = m.Now
		}
		msg.Date = now()
	}
	if msg.MessageID == "" {
		domain := m.Domain
		if domain == "" {
			_, domain, _ = strings.Cut(msg.From.Email, "@")
		}
		msg.MessageID = newMessageID(domain)
	}
	if err := msg.Validate(); err != nil {
		return err
	}
	return m.Transport.Send(ctx, msg)
}

// Templates lê os templates de e-mail na estrutura do CakePHP:
// email/text/<nome>.txt e email/html/<nome>.html, com layouts em
// layout/email/text/<layout>.txt e layout/email/html/<layout>.html. O layout
// insere a mensagem com {{template "content" .}}. O texto usa text/template
// e o HTML usa html/template, que escapa os valores.
type Templates struct {
	FS    fs.FS
	Funcs map[string]any
}

// Render devolve o texto e o HTML. Um formato sem template fica vazio; os
// dois ausentes são erro.
func (t *Templates) Render(layout, name string, data any) (text, html string, err error) {
	text, textOK, err := t.render("text", "txt", layout, name, data)
	if err != nil {
		return "", "", err
	}
	html, htmlOK, err := t.render("html", "html", layout, name, data)
	if err != nil {
		return "", "", err
	}
	if !textOK && !htmlOK {
		return "", "", fmt.Errorf("mailer: template de e-mail %q não encontrado", name)
	}
	return text, html, nil
}

func (t *Templates) render(format, ext, layout, name string, data any) (string, bool, error) {
	view, err := fs.ReadFile(t.FS, "email/"+format+"/"+name+"."+ext)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var frame []byte
	if layout != "" {
		frame, err = fs.ReadFile(t.FS, "layout/email/"+format+"/"+layout+"."+ext)
		if err != nil {
			return "", false, fmt.Errorf("mailer: layout %s/%s: %w", format, layout, err)
		}
	}
	var out bytes.Buffer
	if format == "html" {
		root := htmltemplate.New("layout").Funcs(t.Funcs)
		if frame != nil {
			if _, err = root.Parse(string(frame)); err != nil {
				return "", false, fmt.Errorf("mailer: layout %s: %w", layout, err)
			}
		} else if _, err = root.Parse(`{{template "content" .}}`); err != nil {
			return "", false, err
		}
		if _, err = root.New("content").Parse(string(view)); err != nil {
			return "", false, fmt.Errorf("mailer: template %s: %w", name, err)
		}
		err = root.Execute(&out, data)
	} else {
		root := texttemplate.New("layout").Funcs(t.Funcs)
		if frame != nil {
			if _, err = root.Parse(string(frame)); err != nil {
				return "", false, fmt.Errorf("mailer: layout %s: %w", layout, err)
			}
		} else if _, err = root.Parse(`{{template "content" .}}`); err != nil {
			return "", false, err
		}
		if _, err = root.New("content").Parse(string(view)); err != nil {
			return "", false, fmt.Errorf("mailer: template %s: %w", name, err)
		}
		err = root.Execute(&out, data)
	}
	if err != nil {
		return "", false, fmt.Errorf("mailer: template %s: %w", name, err)
	}
	return out.String(), true, nil
}
