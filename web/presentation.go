package web

import (
	"encoding/xml"
	"errors"
	"net/http"

	"github.com/gabrielsouto/vereda/view"
)

// Format identifica o formato explicitamente escolhido pela rota ou action.
type Format uint8

const (
	HTMLFormat Format = iota
	JSONFormat
	XMLFormat
)

// Presentation escolhe como responder o resultado de uma action. A opção
// HTML usa Views e Template. JSON e XML usam a biblioteca padrão.
// Em XML, passe um struct ou um xml.Marshaler que produza um único elemento raiz.
type Presentation struct {
	Format   Format
	Views    *view.View
	Template string
}

// Present liga a apresentação à action tipada. A rota pode escolher a apresentação.
func Present[T any](p Presentation, action Action[T]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, err := action(r)
		p.Reply(w, r, value, err)
	}
}

// Reply responde com HTTP 200 ou o status do erro, no formato escolhido.
func (p Presentation) Reply(w http.ResponseWriter, r *http.Request, value any, err error) {
	switch p.Format {
	case HTMLFormat:
		writeHTML(w, r, p.Views, p.Template, value, err)
	case JSONFormat:
		ReplyJSON(w, http.StatusOK, value, err)
	case XMLFormat:
		replyXML(w, value, err)
	default:
		http.Error(w, "Erro interno", http.StatusInternalServerError)
	}
}

type xmlFailure struct {
	XMLName xml.Name `xml:"error"`
	Message string   `xml:"message"`
}

func replyXML(w http.ResponseWriter, value any, err error) {
	status := http.StatusOK
	var body []byte
	if err == nil {
		body, err = xml.Marshal(value)
		if err == nil && len(body) == 0 {
			err = errors.New("web: a resposta XML precisa de um elemento raiz")
		}
	}
	if err != nil {
		page := describeError(err)
		status = page.Status
		reportHTTPError(w, status, err)
		if customError(w,XMLFormat,page){return}
		errorHeaders(w)
		body, _ = xml.Marshal(xmlFailure{Message: page.Message})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(status)
	w.Write([]byte(xml.Header))
	w.Write(body)
}
