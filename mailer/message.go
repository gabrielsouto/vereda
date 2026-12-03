// Package mailer compõe mensagens de e-mail e as entrega por transportes
// configuráveis, como o Cake\Mailer do CakePHP. Message corresponde ao
// Cake\Mailer\Message: remetente, destinatários, assunto, cabeçalhos, partes
// de texto e HTML e anexos. Transport corresponde a um EmailTransport, com
// SMTP para entregas reais, Memory para testes e Debug para desenvolvimento.
package mailer

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"path"
	"slices"
	"strings"
	"time"
)

// Address é um endereço com nome opcional.
type Address struct {
	Name  string
	Email string
}

// Addr monta um endereço; o nome pode ficar vazio.
func Addr(email, name string) Address { return Address{Name: name, Email: email} }

// String devolve o endereço como cabeçalho, com o nome codificado quando
// tiver acentos.
func (a Address) String() string {
	return (&mail.Address{Name: a.Name, Address: a.Email}).String()
}

func (a Address) validate() error {
	if strings.ContainsAny(a.Name+a.Email, "\r\n") {
		return ErrHeaderInjection
	}
	parsed, err := mail.ParseAddress(a.Email)
	if err != nil || parsed.Address != a.Email {
		return fmt.Errorf("mailer: endereço inválido %q", a.Email)
	}
	return nil
}

// Attachment é um arquivo anexado. Com ContentID, o anexo fica embutido e
// o HTML o referencia por cid:, como 'contentId' em setAttachments().
type Attachment struct {
	Name        string
	ContentType string
	Data        []byte
	ContentID   string
}

func (a Attachment) contentType() string {
	if a.ContentType != "" {
		return a.ContentType
	}
	if t := mime.TypeByExtension(path.Ext(a.Name)); t != "" {
		return t
	}
	return "application/octet-stream"
}

// Message é uma mensagem pronta para um transporte.
type Message struct {
	From    Address
	ReplyTo []Address
	To      []Address
	Cc      []Address
	// Bcc entra no envelope SMTP e nunca nos cabeçalhos.
	Bcc     []Address
	Subject string
	// Headers guarda cabeçalhos adicionais, como addHeaders() no Cake.
	Headers     map[string]string
	Text        string
	HTML        string
	Attachments []Attachment
	// Date e MessageID são preenchidos pelo Mailer quando ficam vazios.
	Date      time.Time
	MessageID string
}

// ErrHeaderInjection indica quebra de linha num cabeçalho ou endereço.
var ErrHeaderInjection = errors.New("mailer: quebra de linha em cabeçalho")

// ErrNoRecipients indica uma mensagem sem To, Cc ou Bcc.
var ErrNoRecipients = errors.New("mailer: mensagem sem destinatários")

// Attach acrescenta um anexo.
func (m *Message) Attach(name, contentType string, data []byte) *Message {
	m.Attachments = append(m.Attachments, Attachment{Name: name, ContentType: contentType, Data: data})
	return m
}

// SetHeader define um cabeçalho adicional.
func (m *Message) SetHeader(name, value string) *Message {
	if m.Headers == nil {
		m.Headers = map[string]string{}
	}
	m.Headers[textproto.CanonicalMIMEHeaderKey(name)] = value
	return m
}

// Recipients devolve os endereços do envelope: To, Cc e Bcc, sem repetição.
func (m *Message) Recipients() []string {
	var out []string
	for _, list := range [][]Address{m.To, m.Cc, m.Bcc} {
		for _, a := range list {
			if !slices.Contains(out, a.Email) {
				out = append(out, a.Email)
			}
		}
	}
	return out
}

// Validate confere remetente, destinatários e cabeçalhos.
func (m *Message) Validate() error {
	if err := m.From.validate(); err != nil {
		return fmt.Errorf("remetente: %w", err)
	}
	if len(m.To)+len(m.Cc)+len(m.Bcc) == 0 {
		return ErrNoRecipients
	}
	for _, list := range [][]Address{m.ReplyTo, m.To, m.Cc, m.Bcc} {
		for _, a := range list {
			if err := a.validate(); err != nil {
				return err
			}
		}
	}
	if strings.ContainsAny(m.Subject+m.MessageID, "\r\n") {
		return ErrHeaderInjection
	}
	for name, value := range m.Headers {
		if name == "" || strings.ContainsAny(name, "\r\n: ") || strings.ContainsAny(value, "\r\n") {
			return ErrHeaderInjection
		}
		if reserved[textproto.CanonicalMIMEHeaderKey(name)] {
			return fmt.Errorf("mailer: o cabeçalho %s é definido pela mensagem", name)
		}
	}
	if m.Text == "" && m.HTML == "" {
		return errors.New("mailer: mensagem sem texto nem HTML")
	}
	return nil
}

var reserved = map[string]bool{
	"From": true, "To": true, "Cc": true, "Bcc": true, "Reply-To": true, "Subject": true, "Date": true,
	"Message-Id": true, "Mime-Version": true, "Content-Type": true, "Content-Transfer-Encoding": true,
}

// Bytes devolve a mensagem no formato RFC 5322, com linhas terminadas em
// CRLF e partes MIME.
func (m *Message) Bytes() ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	header := func(name, value string) { fmt.Fprintf(&b, "%s: %s\r\n", name, value) }
	if !m.Date.IsZero() {
		header("Date", m.Date.Format(time.RFC1123Z))
	}
	header("From", m.From.String())
	list := func(name string, addresses []Address) {
		if len(addresses) == 0 {
			return
		}
		parts := make([]string, len(addresses))
		for i, a := range addresses {
			parts[i] = a.String()
		}
		header(name, strings.Join(parts, ",\r\n "))
	}
	list("Reply-To", m.ReplyTo)
	list("To", m.To)
	list("Cc", m.Cc)
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	if m.MessageID != "" {
		header("Message-ID", m.MessageID)
	}
	for _, name := range slices.Sorted(maps.Keys(m.Headers)) {
		header(textproto.CanonicalMIMEHeaderKey(name), mime.QEncoding.Encode("utf-8", m.Headers[name]))
	}
	header("MIME-Version", "1.0")
	if err := m.writeBody(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// part é uma parte MIME: folha com corpo ou contêiner multipart.
type part struct {
	header   textproto.MIMEHeader
	body     func(io.Writer) error
	children []part
	kind     string
}

func (m *Message) writeBody(w *bytes.Buffer) error {
	var inline, attached []Attachment
	for _, a := range m.Attachments {
		if a.ContentID != "" && m.HTML != "" {
			inline = append(inline, a)
		} else {
			attached = append(attached, a)
		}
	}
	var alternatives []part
	if m.Text != "" {
		alternatives = append(alternatives, textPart("text/plain", m.Text))
	}
	if m.HTML != "" {
		html := textPart("text/html", m.HTML)
		if len(inline) > 0 {
			children := []part{html}
			for _, a := range inline {
				children = append(children, attachmentPart(a, "inline"))
			}
			html = part{kind: "related", children: children}
		}
		alternatives = append(alternatives, html)
	}
	body := alternatives[0]
	if len(alternatives) > 1 {
		body = part{kind: "alternative", children: alternatives}
	}
	if len(attached) > 0 {
		children := []part{body}
		for _, a := range attached {
			children = append(children, attachmentPart(a, "attachment"))
		}
		body = part{kind: "mixed", children: children}
	}
	header, err := body.render()
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(header.header)) {
		fmt.Fprintf(w, "%s: %s\r\n", name, header.header.Get(name))
	}
	w.WriteString("\r\n")
	_, err = w.Write(header.data)
	return err
}

type rendered struct {
	header textproto.MIMEHeader
	data   []byte
}

func (p part) render() (rendered, error) {
	var buf bytes.Buffer
	if p.kind == "" {
		if err := p.body(&buf); err != nil {
			return rendered{}, err
		}
		return rendered{p.header, buf.Bytes()}, nil
	}
	mw := multipart.NewWriter(&buf)
	for _, child := range p.children {
		r, err := child.render()
		if err != nil {
			return rendered{}, err
		}
		w, err := mw.CreatePart(r.header)
		if err != nil {
			return rendered{}, err
		}
		if _, err := w.Write(r.data); err != nil {
			return rendered{}, err
		}
	}
	if err := mw.Close(); err != nil {
		return rendered{}, err
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Type", mime.FormatMediaType("multipart/"+p.kind, map[string]string{"boundary": mw.Boundary()}))
	return rendered{header, buf.Bytes()}, nil
}

func textPart(contentType, text string) part {
	header := textproto.MIMEHeader{}
	header.Set("Content-Type", contentType+"; charset=utf-8")
	header.Set("Content-Transfer-Encoding", "quoted-printable")
	return part{header: header, body: func(w io.Writer) error {
		qp := quotedprintable.NewWriter(w)
		if _, err := io.WriteString(qp, strings.ReplaceAll(text, "\r\n", "\n")); err != nil {
			return err
		}
		return qp.Close()
	}}
}

func attachmentPart(a Attachment, disposition string) part {
	header := textproto.MIMEHeader{}
	header.Set("Content-Type", mime.FormatMediaType(a.contentType(), map[string]string{"name": a.Name}))
	header.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": a.Name}))
	header.Set("Content-Transfer-Encoding", "base64")
	if a.ContentID != "" {
		header["Content-ID"] = []string{"<" + a.ContentID + ">"} // grafia usual da RFC 2392
	}
	return part{header: header, body: func(w io.Writer) error {
		encoded := base64.StdEncoding.EncodeToString(a.Data)
		for len(encoded) > 76 {
			if _, err := io.WriteString(w, encoded[:76]+"\r\n"); err != nil {
				return err
			}
			encoded = encoded[76:]
		}
		_, err := io.WriteString(w, encoded+"\r\n")
		return err
	}}
}

func newMessageID(domain string) string {
	if domain == "" {
		domain = "localhost"
	}
	return "<" + rand.Text() + "@" + domain + ">"
}
