package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/view"
)

var ErrNotFound = errors.New("recurso não encontrado")

var ErrBadRequest = errors.New("corpo JSON inválido")

// ErrConflict indica uma operação incompatível com os registros existentes.
var ErrConflict = errors.New("conflito com os registros existentes")

// Limite do corpo JSON aceito por uma action de criação.
const maxBody = 1 << 20

// Action é uma action já ligada à forma como lê a requisição.
type Action[T any] func(*http.Request) (T, error)

// Query entrega à action a query string, como $this->request->getQueryParams() no Cake.
func Query[T any](action func(context.Context, url.Values) (T, error)) Action[T] {
	return func(r *http.Request) (T, error) { return action(r.Context(), r.URL.Query()) }
}

// Param entrega à action o parâmetro nomeado no padrão do ServeMux.
func Param[T any](param string, action func(context.Context, string) (T, error)) Action[T] {
	return func(r *http.Request) (T, error) { return action(r.Context(), r.PathValue(param)) }
}

// JSON responde com a mesma serialização e tratamento de erros de Render.
func JSON[T any](action Action[T]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, err := action(r)
		writeJSON(w, http.StatusOK, value, err)
	}
}

// ReplyJSON escreve o resultado de uma action que escolhe seu status HTTP.
func ReplyJSON(w http.ResponseWriter, status int, value any, err error) {
	if err == nil && status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	writeJSON(w, status, value, err)
}

// Render responde HTML com o template indicado ou JSON, conforme o cabeçalho
// Accept, como viewClasses() devolvendo [JsonView::class] num controller do Cake.
// Um ErrNotFound usa o template Error/not_found; outro erro, Error/error500.
func Render[T any](v *view.View, template string, action Action[T]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, err := action(r)
		if wantsJSON(r) {
			writeJSON(w, http.StatusOK, value, err)
			return
		}
		writeHTML(w, r, v, template, value, err)
	}
}

// Created decodifica o corpo JSON em In, chama a action e responde 201 com o
// cabeçalho Location indicado por location. Campos do corpo que In não declara
// são ignorados, como os campos fora de $_accessible numa Entity do Cake.
// Uma action que devolve validation.Errors gera 422 com {"errors": ...}.
func Created[In, Out any](action func(context.Context, In) (Out, error), location func(Out) string) http.HandlerFunc {
	bound := decodeJSON(action)
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := bound(w, r)
		if err == nil {
			w.Header().Set("Location", location(out))
		}
		writeJSON(w, http.StatusCreated, out, err)
	}
}

// JSONCommand decodifica o corpo JSON e responde com o resultado da ação.
func JSONCommand[In, Out any](action func(context.Context, In) (Out, error)) http.HandlerFunc {
	bound := decodeJSON(action)
	return func(w http.ResponseWriter, r *http.Request) {
		value, err := bound(w, r)
		writeJSON(w, http.StatusOK, value, err)
	}
}

func decodeJSON[In, Out any](action func(context.Context, In) (Out, error)) func(http.ResponseWriter, *http.Request) (Out, error) {
	return func(w http.ResponseWriter, r *http.Request) (Out, error) {
		var in In
		if r.Body == nil {
			var zero Out
			return zero, ErrBadRequest
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
		err := decoder.Decode(&in)
		if err == nil {
			// Require a single complete JSON value, including the final EOF.
			var extra json.RawMessage
			if trailing := decoder.Decode(&extra); trailing != io.EOF {
				if trailing == nil { trailing = ErrBadRequest }
				err = trailing
			}
		}
		if err != nil {
			var zero Out
			var limit *http.MaxBytesError
			if errors.As(err,&limit) { return zero, HTTPError{Status:http.StatusRequestEntityTooLarge,Message:"Corpo da requisição excede o limite"} }
			return zero, ErrBadRequest
		}
		return action(r.Context(), in)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any, err error) {
	var invalid validation.Errors
	if errors.As(err, &invalid) {
		reportHTTPError(w, http.StatusUnprocessableEntity, err)
		body, _ := json.Marshal(map[string]validation.Errors{"errors": invalid})
		errorHeaders(w)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		w.Write(body)
		return
	}
	var body []byte
	if err == nil {
		body, err = json.Marshal(value)
	}
	if err != nil {
		page := describeError(err)
		reportHTTPError(w, page.Status, err)
		writeJSONFailure(w, page)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(body)
}

func errorHeaders(w http.ResponseWriter) {
	for _, name := range []string{"Location", "Content-Length", "Content-Encoding", "Content-Range", "ETag", "Last-Modified"} {
		w.Header().Del(name)
	}
	w.Header().Set("Cache-Control", "private, no-store")
}

func writeJSONFailure(w http.ResponseWriter, page errorPage) {
	if customError(w,JSONFormat,page){return}
	errorHeaders(w)
	body, _ := json.Marshal(map[string]string{"error": page.Message})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(page.Status)
	w.Write(body)
}

// HTML renderiza um template dentro do layout, com as mensagens Flash, para
// actions que tratam a resposta sozinhas, como o login.
func HTML(w http.ResponseWriter, r *http.Request, v *view.View, template string, value any, flashes ...view.Flash) {
	writeHTML(w, r, v, template, value, nil, flashes...)
}

// writeHTML renderiza a página com as mensagens Flash pendentes da requisição
// anterior e as desta resposta.
func writeHTML(w http.ResponseWriter, r *http.Request, v *view.View, template string, value any, err error, flashes ...view.Flash) {
	if err != nil {
		page := describeError(err)
		reportHTTPError(w, page.Status, err)
		writeHTMLFailure(w, r, v, page, flashes)
		return
	}
	renderHTML(w, r, v, template, value, http.StatusOK, flashes...)
}

func writeHTMLFailure(w http.ResponseWriter, r *http.Request, v *view.View, page errorPage, flashes []view.Flash) {
	if customError(w,HTMLFormat,page){return}
	errorHeaders(w)
	page.RequestID = w.Header().Get("X-Request-ID")
	template := "Error/http_error"
	switch {
	case page.Status == http.StatusNotFound && page.Message == "Recurso não encontrado":
		template = "Error/not_found"
	case page.Status == http.StatusForbidden && page.Message == "Acesso negado":
		template = "Error/forbidden"
	case page.Status >= 500:
		template = "Error/error500"
	}
	if v == nil || !v.Has(template) {
		http.Error(w, page.Message, page.Status)
		return
	}
	renderHTML(w, r, v, template, page, page.Status, flashes...)
}

func renderHTML(w http.ResponseWriter, r *http.Request, v *view.View, template string, value any, status int, flashes ...view.Flash) {
	flashes = append(takeFlash(w, r), flashes...)
	// Renderiza antes de escrever, para uma falha do template virar 500 e não uma página pela metade.
	var body bytes.Buffer
	if err := v.Render(&body, r, template, value, flashes...); err != nil {
		reportHTTPError(w, http.StatusInternalServerError, err)
		errorHeaders(w)
		http.Error(w, "Erro interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(body.Bytes())
}
