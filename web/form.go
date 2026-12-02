package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"example.org/vereda/validation"
	"example.org/vereda/view"
)

// Form atende uma tela de formulário HTML, como o add() do tutorial do Cake:
//   - GET mostra o formulário vazio;
//   - POST com dados válidos salva, guarda a mensagem Saved e redireciona;
//   - POST com erros de validação mostra o formulário de novo, com os valores
//     digitados, os erros junto aos campos e a mensagem Failed.
//
// Load fornece os dados próprios da tela, como os autores de um <select>.
// Save é a mesma action usada pela API JSON.
type Form[In, Out, Data any] struct {
	View     *view.View
	Template string
	Load     func(context.Context) (Data, error)
	Save     func(context.Context, In) (Out, error)
	Redirect string
	Saved    string
	Failed   string
}

func (f Form[In, Out, Data]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	values := url.Values{}
	var errs validation.Errors
	var flashes []view.Flash

	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Formulário inválido", http.StatusBadRequest)
			return
		}
		values = r.PostForm
		var in In
		decodeForm(values, &in)
		_, err := f.Save(r.Context(), in)
		switch {
		case err == nil:
			setFlash(w, view.Flash{Kind: "success", Message: f.Saved})
			http.Redirect(w, r, f.Redirect, http.StatusFound)
			return
		case errors.As(err, &errs):
			flashes = append(flashes, view.Flash{Kind: "error", Message: f.Failed})
		default:
			writeHTML(w, r, f.View, f.Template, nil, err)
			return
		}
	}

	data, err := f.Load(r.Context())
	if err != nil {
		writeHTML(w, r, f.View, f.Template, nil, err)
		return
	}
	form := view.FormData{Values: values, Errors: errs, Data: data}
	writeHTML(w, r, f.View, f.Template, form, nil, flashes...)
}

// formValue é implementada por validation.Field.
type formValue interface{ SetFormValue(string) }

// decodeForm preenche os campos de dst que implementam SetFormValue, pelo nome
// da tag json. Campos ausentes do formulário ficam como "não enviados", e
// campos do formulário que dst não declara são ignorados, como $_accessible.
func decodeForm(values url.Values, dst any) {
	v := reflect.ValueOf(dst).Elem()
	for i := range v.NumField() {
		field := v.Type().Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" || name == "-" || !field.IsExported() {
			continue
		}
		setter, ok := v.Field(i).Addr().Interface().(formValue)
		if !ok {
			continue
		}
		if vals, sent := values[name]; sent {
			setter.SetFormValue(vals[0])
		}
	}
}
