package web

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/view"
)

// FormBinding associa um campo do formulário HTML a uma parte do input tipado.
type FormBinding[T any] struct {
	bind func(*T, url.Values, string) bool
}

// FormSchema declara os campos aceitos em um formulário HTML.
type FormSchema[T any] []FormBinding[T]

func (s FormSchema[T]) bind(dst *T, values url.Values, prefix string) bool {
	present := false
	for _, field := range s {
		if field.bind(dst, values, prefix) {
			present = true
		}
	}
	return present
}

// BindField associa um nome HTML a um Field do input.
func BindField[T, V any](name string, field func(*T) *validation.Field[V]) FormBinding[T] {
	return FormBinding[T]{bind: func(dst *T, values url.Values, parent string) bool {
		key := formFieldName(parent, name)
		if hasFormChildren(values, key) {
			*field(dst) = validation.Field[V]{Present: true, Invalid: true}
			return true
		}
		texts := values[key]
		if len(texts) == 0 {
			return false
		}
		text := texts[len(texts)-1]
		values.Set(key, text)
		field(dst).SetFormValue(text)
		return true
	}}
}

// BindObject associa um objeto HTML, como sender[email], a um Field composto.
func BindObject[T, V any](name string, field func(*T) *validation.Field[V], children FormSchema[V]) FormBinding[T] {
	return FormBinding[T]{bind: func(dst *T, values url.Values, parent string) bool {
		key := formFieldName(parent, name)
		if texts := values[key]; len(texts) > 0 {
			empty := texts[len(texts)-1] == ""
			*field(dst) = validation.Field[V]{Present: true, Null: empty, Invalid: !empty}
			return true
		}
		var child V
		// Um objeto com campos desconhecidos ainda foi enviado.
		present := children.bind(&child, values, key) || hasFormChildren(values, key)
		if present {
			*field(dst) = validation.Field[V]{Present: true, Value: child}
		}
		return present
	}}
}

func hasFormChildren(values url.Values, key string) bool {
	prefix := key + "["
	for field := range values {
		if strings.HasPrefix(field, prefix) {
			return true
		}
	}
	return false
}

func formFieldName(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "[" + name + "]"
}

// FormAction declara as regras e a ação de um formulário independente.
type FormAction[In, Out any] struct {
	Validate validation.Validator[In]
	Process  func(context.Context, In) (Out, error)
}

// Run executa a ação uma vez quando todos os campos forem válidos.
func (f FormAction[In, Out]) Run(ctx context.Context, in In) (Out, error) {
	if err := f.Validate.Validate(in, validation.Create); err != nil {
		var zero Out
		return zero, err
	}
	return f.Process(ctx, in)
}

// StandaloneForm usa a mesma FormAction para envios HTML ou JSON.
// O template recebe view.FormData. Data contém *Out depois de um envio válido.
type StandaloneForm[In, Out any] struct {
	FormAction[In, Out]
	Schema   FormSchema[In]
	View     *view.View
	Template string
}

func (f StandaloneForm[In, Out]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		writeHTML(w, r, f.View, f.Template, view.FormData{}, nil)
	case http.MethodPost:
		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		switch contentType {
		case "application/json":
			JSONCommand(f.Run)(w, r)
		case "application/x-www-form-urlencoded":
			f.postHTML(w, r)
		default:
			http.Error(w, "Formato de formulário não aceito", http.StatusUnsupportedMediaType)
		}
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "Método não permitido", http.StatusMethodNotAllowed)
	}
}

func (f StandaloneForm[In, Out]) postHTML(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido", http.StatusBadRequest)
		return
	}
	var in In
	f.Schema.bind(&in, r.PostForm, "")
	form := view.FormData{Values: r.PostForm}
	out, err := f.Run(r.Context(), in)
	var errs validation.Errors
	switch {
	case err == nil:
		form.Data = &out
		writeHTML(w, r, f.View, f.Template, form, nil)
	case errors.As(err, &errs):
		form.Errors = errs
		renderHTML(w, r, f.View, f.Template, form, http.StatusUnprocessableEntity)
	default:
		writeHTML(w, r, f.View, f.Template, nil, err)
	}
}
