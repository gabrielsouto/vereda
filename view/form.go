package view

import (
	"html/template"
	"net/url"
	"strconv"
	"strings"

	"example.org/vereda/orm"
	"example.org/vereda/validation"
)

// FormData é o que um template de formulário recebe: os valores enviados,
// os erros de validação e os dados próprios da tela (por exemplo, os autores).
type FormData struct {
	Values url.Values
	Errors validation.Errors
	Data   any
}

// Form gera campos com a marcação do FormHelper do CakePHP 5: a div "input",
// o label, a classe "form-error" e a mensagem em "error-message".
// No template: {{with form .}}{{.Text "title" "Título" 200}}{{end}}.
type Form struct {
	data FormData
}

func formHelper(d FormData) Form { return Form{data: d} }

// domID segue a convenção do Cake para ids: user_id vira user-id.
func domID(field string) string { return strings.ReplaceAll(field, "_", "-") }

func (f Form) wrap(kind, field, label, control string) template.HTML {
	return f.wrapClass("input "+kind+" required", field, label, control)
}

// Input equivale a $this->Form->control($field, ['label' => $label]) num campo de
// texto opcional, como um campo virtual sem coluna no banco (tag_string).
func (f Form) Input(field, label string) template.HTML {
	id := esc(domID(field))
	control := `<input type="text" name="` + esc(field) + `" id="` + id + `" value="` + esc(f.data.Values.Get(field)) + `"` + f.errorClass(field) + `>`
	return f.wrapClass("input text", field, label, control)
}

func (f Form) wrapClass(class, field, label, control string) template.HTML {
	msg := f.firstError(field)
	if msg != "" {
		class += " error"
	}
	var b strings.Builder
	b.WriteString(`<div class="` + class + `"><label for="` + esc(domID(field)) + `">` + esc(label) + `</label>`)
	b.WriteString(control)
	if msg != "" {
		b.WriteString(`<div class="error-message" id="` + esc(domID(field)) + `-error">` + esc(msg) + `</div>`)
	}
	b.WriteString(`</div>`)
	return template.HTML(b.String())
}

func (f Form) errorClass(field string) string {
	if f.firstError(field) != "" {
		return ` class="form-error"`
	}
	return ""
}

// firstError devolve a mensagem do campo. Com setStopOnFailure() há uma por campo.
func (f Form) firstError(field string) string {
	for _, msg := range f.data.Errors[field] {
		return msg
	}
	return ""
}

// Text equivale a $this->Form->control($field, ['label' => $label]) num campo de texto.
func (f Form) Text(field, label string, maxLength int) template.HTML {
	id := esc(domID(field))
	control := `<input type="text" name="` + esc(field) + `" id="` + id + `" required="required" maxlength="` +
		strconv.Itoa(maxLength) + `" value="` + esc(f.data.Values.Get(field)) + `"` + f.errorClass(field) + `>`
	return f.wrap("text", field, label, control)
}

// Select equivale a $this->Form->control($field, ['options' => ..., 'empty' => $empty]).
func (f Form) Select(field, label, empty string, options []orm.Option) template.HTML {
	current := f.data.Values.Get(field)
	var b strings.Builder
	b.WriteString(`<select name="` + esc(field) + `" id="` + esc(domID(field)) + `" required="required"` + f.errorClass(field) + `>`)
	// Como no Cake, a opção vazia fica marcada quando o formulário voltou com o campo vazio.
	if _, sent := f.data.Values[field]; sent && current == "" {
		b.WriteString(`<option value="" selected="selected">` + esc(empty) + `</option>`)
	} else {
		b.WriteString(`<option value="">` + esc(empty) + `</option>`)
	}
	for _, o := range options {
		selected := ""
		if o.Value == current {
			selected = ` selected="selected"`
		}
		b.WriteString(`<option value="` + esc(o.Value) + `"` + selected + `>` + esc(o.Label) + `</option>`)
	}
	b.WriteString(`</select>`)
	return f.wrap("select", field, label, b.String())
}

// Error equivale a $this->Form->error($field): a mensagem de um campo sem controle
// próprio na tela, como o slug calculado a partir do título.
func (f Form) Error(field string) template.HTML {
	msg := f.firstError(field)
	if msg == "" {
		return ""
	}
	return template.HTML(`<div class="error-message" id="` + esc(domID(field)) + `-error">` + esc(msg) + `</div>`)
}
