package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/view"
)

// Form atende uma tela de formulário HTML, como o add() e o edit() do tutorial do Cake:
//   - GET mostra o formulário, vazio ou com os valores atuais do registro;
//   - POST com dados válidos salva, guarda a mensagem Saved e redireciona;
//   - POST com erros de validação mostra o formulário de novo, com os valores
//     digitados, os erros junto aos campos e a mensagem Failed.
//
// Param é o nome do parâmetro da rota que identifica o registro ("slug" em
// /articles/edit/{slug}); fica vazio na criação, e Load e Save recebem "".
// Load fornece os dados próprios da tela e os valores iniciais dos campos;
// um ErrNotFound vira a página 404.
type Form[In, Out, Data any] struct {
	View     *view.View
	Template string
	Param    string
	Load     func(ctx context.Context, key string) (Data, url.Values, error)
	Save     func(ctx context.Context, key string, in In) (Out, error)
	Redirect string
	Saved    string
	Failed   string
}

func (f Form[In, Out, Data]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := ""
	if f.Param != "" {
		key = r.PathValue(f.Param)
	}
	data, values, err := f.Load(r.Context(), key)
	if err != nil {
		writeHTML(w, r, f.View, f.Template, nil, err)
		return
	}
	if values == nil {
		values = url.Values{}
	}
	var errs validation.Errors
	var flashes []view.Flash

	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Formulário inválido", http.StatusBadRequest)
			return
		}
		var in In
		decodeForm(r.PostForm, &in)
		_, err := f.Save(r.Context(), key, in)
		switch {
		case err == nil:
			SetFlash(w, view.Flash{Kind: "success", Message: f.Saved})
			http.Redirect(w, r, f.Redirect, http.StatusFound)
			return
		case errors.As(err, &errs):
			flashes = append(flashes, view.Flash{Kind: "error", Message: f.Failed})
			// Os campos enviados substituem os atuais, como o FormHelper mostra o que foi digitado.
			for name, v := range r.PostForm {
				values[name] = v
			}
		default:
			writeHTML(w, r, f.View, f.Template, nil, err)
			return
		}
	}

	form := view.FormData{Values: values, Errors: errs, Data: data}
	writeHTML(w, r, f.View, f.Template, form, nil, flashes...)
}

// Post atende uma ação de formulário sem tela própria, como o delete() do
// tutorial: só aceita POST, executa a action e redireciona com a mensagem
// de sucesso que ela devolve. Um ErrNotFound vira a página 404.
func Post(v *view.View, param, redirect string, action func(ctx context.Context, key string) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		message, err := action(r.Context(), r.PathValue(param))
		if err != nil {
			writeHTML(w, r, v, "", nil, err)
			return
		}
		SetFlash(w, view.Flash{Kind: "success", Message: message})
		http.Redirect(w, r, redirect, http.StatusFound)
	}
}

// formValue é implementada por validation.Field; formValues, por validation.IDs.
type formValue interface{ SetFormValue(string) }
type formValues interface{ SetFormValues([]string) }

// decodeForm preenche os campos de dst que implementam SetFormValue ou
// SetFormValues, pelo nome da tag json. Campos ausentes do formulário ficam como "não enviados", e
// campos do formulário que dst não declara são ignorados, como $_accessible.
func decodeForm(values url.Values, dst any) {
	v := reflect.ValueOf(dst).Elem()
	for i := range v.NumField() {
		field := v.Type().Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" || name == "-" || !field.IsExported() {
			continue
		}
		switch setter := v.Field(i).Addr().Interface().(type) {
		case formValue:
			if vals, sent := values[name]; sent {
				setter.SetFormValue(vals[0])
			}
		case formValues:
			// <select multiple name="articles[_ids][]"> e o campo oculto articles[_ids].
			list, sent := values[name+"[]"]
			_, hidden := values[name]
			if sent || hidden {
				setter.SetFormValues(list)
			}
		}
	}
}
