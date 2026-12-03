package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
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
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil {
			var zero Out
			return zero, ErrBadRequest
		}
		return action(r.Context(), in)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any, err error) {
	var body []byte
	if err == nil {
		body, err = json.Marshal(value)
	}
	var invalid validation.Errors
	if errors.As(err, &invalid) {
		body, err = json.Marshal(map[string]validation.Errors{"errors": invalid})
		status = http.StatusUnprocessableEntity
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case err == nil:
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
		body = []byte(`{"error":"Recurso não encontrado"}`)
	case errors.Is(err, ErrBadRequest):
		status = http.StatusBadRequest
		body = []byte(`{"error":"JSON inválido"}`)
	case errors.Is(err, ErrConflict):
		status = http.StatusConflict
		body = []byte(`{"error":"Conflito com os registros existentes"}`)
	case errors.Is(err, ErrForbidden):
		status = http.StatusForbidden
		body = []byte(`{"error":"Acesso negado"}`)
	default:
		log.Print(err)
		w.Header().Del("Location")
		status = http.StatusInternalServerError
		body = []byte(`{"error":"Erro interno"}`)
	}
	w.WriteHeader(status)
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
	status := http.StatusOK
	switch {
	case err == nil:
	case errors.Is(err, ErrNotFound):
		status, template, value = http.StatusNotFound, "Error/not_found", nil
	case errors.Is(err, ErrForbidden):
		status, template, value = http.StatusForbidden, "Error/forbidden", nil
	default:
		log.Print(err)
		status, template, value = http.StatusInternalServerError, "Error/error500", nil
	}
	renderHTML(w, r, v, template, value, status, flashes...)
}

func renderHTML(w http.ResponseWriter, r *http.Request, v *view.View, template string, value any, status int, flashes ...view.Flash) {
	flashes = append(takeFlash(w, r), flashes...)
	// Renderiza antes de escrever, para uma falha do template virar 500 e não uma página pela metade.
	var body bytes.Buffer
	if err := v.Render(&body, r, template, value, flashes...); err != nil {
		log.Print(err)
		http.Error(w, "Erro interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(body.Bytes())
}
