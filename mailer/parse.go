package mailer

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
)

// Parse lê uma mensagem entregue, para testes e laboratórios: decodifica
// endereços, assunto, partes de texto e HTML e anexos. Cabeçalhos fora dos
// campos de Message ficam em Headers.
func Parse(raw []byte) (*Message, error) {
	parsed, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	decoder := mime.WordDecoder{}
	m := &Message{Headers: map[string]string{}}
	addresses := func(name string) ([]Address, error) {
		if parsed.Header.Get(name) == "" {
			return nil, nil
		}
		list, err := parsed.Header.AddressList(name)
		if err != nil {
			return nil, fmt.Errorf("mailer: %s: %w", name, err)
		}
		out := make([]Address, len(list))
		for i, a := range list {
			out[i] = Address{Name: a.Name, Email: a.Address}
		}
		return out, nil
	}
	from, err := addresses("From")
	if err != nil {
		return nil, err
	}
	if len(from) > 0 {
		m.From = from[0]
	}
	if m.ReplyTo, err = addresses("Reply-To"); err != nil {
		return nil, err
	}
	if m.To, err = addresses("To"); err != nil {
		return nil, err
	}
	if m.Cc, err = addresses("Cc"); err != nil {
		return nil, err
	}
	if m.Subject, err = decoder.DecodeHeader(parsed.Header.Get("Subject")); err != nil {
		return nil, err
	}
	m.MessageID = parsed.Header.Get("Message-Id")
	if date, err := parsed.Header.Date(); err == nil {
		m.Date = date
	}
	for name, values := range parsed.Header {
		key := textproto.CanonicalMIMEHeaderKey(name)
		if reserved[key] || key == "Received" || len(values) == 0 {
			continue
		}
		value, err := decoder.DecodeHeader(values[0])
		if err != nil {
			return nil, err
		}
		m.Headers[key] = value
	}
	header := textproto.MIMEHeader(parsed.Header)
	if err := m.readPart(header, parsed.Body); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Message) readPart(header textproto.MIMEHeader, body io.Reader) error {
	mediaType, params, err := mime.ParseMediaType(header.Get("Content-Type"))
	if err != nil {
		mediaType, params = "text/plain", map[string]string{}
	}
	if strings.HasPrefix(mediaType, "multipart/") {
		reader := multipart.NewReader(body, params["boundary"])
		for {
			// NextRawPart preserva Content-Transfer-Encoding, decodificado abaixo.
			p, err := reader.NextRawPart()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if err := m.readPart(p.Header, p); err != nil {
				return err
			}
		}
	}
	var data []byte
	switch strings.ToLower(header.Get("Content-Transfer-Encoding")) {
	case "base64":
		data, err = io.ReadAll(base64.NewDecoder(base64.StdEncoding, body))
	case "quoted-printable":
		data, err = io.ReadAll(quotedprintable.NewReader(body))
	default:
		data, err = io.ReadAll(body)
	}
	if err != nil {
		return err
	}
	disposition, dparams, _ := mime.ParseMediaType(header.Get("Content-Disposition"))
	name := dparams["filename"]
	if name == "" {
		name = params["name"]
	}
	if disposition == "attachment" || name != "" {
		m.Attachments = append(m.Attachments, Attachment{
			Name: name, ContentType: mediaType, Data: data,
			ContentID: strings.Trim(header.Get("Content-Id"), "<>"),
		})
		return nil
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	switch mediaType {
	case "text/html":
		m.HTML = text
	default:
		m.Text = text
	}
	return nil
}
