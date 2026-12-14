package view

import (
	"html/template"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/validation"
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

// Hidden gera um campo oculto com valor fornecido pela aplicação.
func (f Form) Hidden(field, value string) template.HTML {
	return template.HTML(`<input type="hidden" name="` + esc(formName(field)) + `" value="` + esc(value) + `">`)
}

// domID segue a convenção do Cake para ids: user_id vira user-id.
func domID(field string) string { return strings.ReplaceAll(field, "_", "-") }

func (f Form) wrap(kind, field, label, control string) template.HTML {
	return f.wrapClass("input "+kind+" required", field, label, control)
}

// Email equivale a $this->Form->control('email', ['required' => true]): o Cake
// escolhe type="email" pelo nome do campo.
func (f Form) Email(field, label string) template.HTML {
	control := `<input type="email" name="` + esc(field) + `" id="` + esc(domID(field)) + `" required="required" value="` + esc(f.data.Values.Get(field)) + `"` + f.errorClass(field) + `>`
	return f.wrapClass("input email required", field, label, control)
}

// Password equivale a $this->Form->control('password', ['required' => true]).
// Como no Cake, a senha digitada nunca volta para a página.
func (f Form) Password(field, label string) template.HTML {
	control := `<input type="password" name="` + esc(field) + `" id="` + esc(domID(field)) + `" required="required"` + f.errorClass(field) + `>`
	return f.wrapClass("input password required", field, label, control)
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
	b.WriteString(f.errorHTML(field))
	b.WriteString(`</div>`)
	return template.HTML(b.String())
}

func (f Form) errorClass(field string) string {
	if f.firstError(field) != "" {
		return ` class="form-error"`
	}
	return ""
}

// ruleOrder é a ordem em que o validador do Cake confere as regras; as
// mensagens de um campo aparecem nessa ordem.
var ruleOrder = []string{"_required", "_empty", "scalar", "integer", "minLength", "maxLength", "unique", "_existsIn", "_isUnique"}

// messages devolve as mensagens do campo em ordem de regra.
func (f Form) messages(field string) []string {
	errs := f.data.Errors[field]
	var out []string
	for _, rule := range ruleOrder {
		if msg, ok := errs[rule]; ok {
			out = append(out, msg)
		}
	}
	var rest []string
	for rule := range errs {
		if !slices.Contains(ruleOrder, rule) {
			rest = append(rest, rule)
		}
	}
	sort.Strings(rest)
	for _, rule := range rest {
		out = append(out, errs[rule])
	}
	return out
}

func (f Form) firstError(field string) string {
	if msgs := f.messages(field); len(msgs) > 0 {
		return msgs[0]
	}
	return ""
}

// errorHTML segue o FormHelper: uma mensagem vai direto na div; várias, numa lista.
func (f Form) errorHTML(field string) string {
	msgs := f.messages(field)
	if len(msgs) == 0 {
		return ""
	}
	body := esc(msgs[0])
	if len(msgs) > 1 {
		body = "<ul>"
		for _, m := range msgs {
			body += "<li>" + esc(m) + "</li>"
		}
		body += "</ul>"
	}
	return `<div class="error-message" id="` + esc(domID(field)) + `-error">` + body + `</div>`
}

// Text equivale a $this->Form->control($field, ['label' => $label]) num campo de texto.
func (f Form) Text(field, label string, maxLength int) template.HTML {
	id := esc(domID(field))
	control := `<input type="text" name="` + esc(field) + `" id="` + id + `" required="required" maxlength="` +
		strconv.Itoa(maxLength) + `" value="` + esc(f.data.Values.Get(field)) + `"` + f.errorClass(field) + `>`
	return f.wrap("text", field, label, control)
}

// OptionalText é o Text de uma coluna que aceita nulo: o Cake não marca
// required quando o validador permite o campo vazio.
func (f Form) OptionalText(field, label string, maxLength int) template.HTML {
	control := `<input type="text" name="` + esc(field) + `" id="` + esc(domID(field)) + `" maxlength="` +
		strconv.Itoa(maxLength) + `" value="` + esc(f.data.Values.Get(field)) + `"` + f.errorClass(field) + `>`
	return f.wrapClass("input text", field, label, control)
}

// Textarea equivale ao control() de uma coluna text, que o FormHelper
// desenha com rows="5".
func (f Form) Textarea(field, label string, required bool) template.HTML {
	attrs := ""
	class := "input textarea"
	if required {
		attrs, class = ` required="required"`, class+" required"
	}
	control := `<textarea name="` + esc(field) + `" id="` + esc(domID(field)) + `"` + attrs + ` rows="5"` + f.errorClass(field) + `>` +
		esc(f.data.Values.Get(field)) + `</textarea>`
	return f.wrapClass(class, field, label, control)
}

// Number equivale ao control() de uma coluna inteira: type="number".
func (f Form) Number(field, label string, required bool) template.HTML {
	attrs := ""
	class := "input number"
	if required {
		attrs, class = ` required="required"`, class+" required"
	}
	control := `<input type="number" name="` + esc(field) + `" id="` + esc(domID(field)) + `"` + attrs +
		` value="` + esc(f.data.Values.Get(field)) + `"` + f.errorClass(field) + `>`
	return f.wrapClass(class, field, label, control)
}

// Checkbox equivale ao control() de uma coluna boolean: o campo oculto "0"
// garante o envio desmarcado, e o label envolve o checkbox "1".
func (f Form) Checkbox(field, label string) template.HTML {
	name, id := esc(field), esc(domID(field))
	checked := ""
	if v := f.data.Values.Get(field); v == "1" || v == "true" {
		checked = ` checked="checked"`
	}
	class := "input checkbox"
	if f.firstError(field) != "" {
		class += " error"
	}
	return template.HTML(`<div class="` + class + `"><input type="hidden" name="` + name + `" value="0"><label for="` + id +
		`"><input type="checkbox" name="` + name + `" value="1" id="` + id + `"` + checked + f.errorClass(field) + `>` + esc(label) +
		`</label>` + f.errorHTML(field) + `</div>`)
}

// Select equivale a $this->Form->control($field, ['options' => ..., 'empty' => $empty]).
func (f Form) Select(field, label, empty string, options []orm.Option) template.HTML {
	return f.selectControl(field, label, empty, options, true)
}

// OptionalSelect deixa a opção vazia selecionável em chaves estrangeiras opcionais.
func (f Form) OptionalSelect(field, label, empty string, options []orm.Option) template.HTML {
	return f.selectControl(field, label, empty, options, false)
}

func (f Form) selectControl(field, label, empty string, options []orm.Option, required bool) template.HTML {
	current := f.data.Values.Get(field)
	var b strings.Builder
	b.WriteString(`<select name="` + esc(field) + `" id="` + esc(domID(field)) + `"`)
	if required {
		b.WriteString(` required="required"`)
	}
	b.WriteString(f.errorClass(field) + `>`)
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
	if required {
		return f.wrap("select", field, label, b.String())
	}
	return f.wrapClass("input select", field, label, b.String())
}

// MultiSelect equivale a $this->Form->control('articles._ids', ['options' => ...]):
// o campo oculto vazio e o <select multiple> de uma associação belongsToMany.
func (f Form) MultiSelect(field, label string, options []orm.Option) template.HTML {
	name := formName(field)
	selected := f.data.Values[name+"[]"]
	var b strings.Builder
	b.WriteString(`<input type="hidden" name="` + esc(name) + `" value="">`)
	b.WriteString(`<select name="` + esc(name) + `[]" multiple="multiple" id="` + esc(domID(strings.ReplaceAll(field, ".", "-"))) + `">`)
	for _, o := range options {
		sel := ""
		for _, v := range selected {
			if v == o.Value {
				sel = ` selected="selected"`
				break
			}
		}
		b.WriteString(`<option value="` + esc(o.Value) + `"` + sel + `>` + esc(o.Label) + `</option>`)
	}
	b.WriteString(`</select>`)
	return f.wrapClass("input select", strings.ReplaceAll(field, ".", "-"), label, b.String())
}

// formName converte a notação do Cake em nome de campo: articles._ids vira articles[_ids].
func formName(field string) string {
	head, rest, found := strings.Cut(field, ".")
	if !found {
		return field
	}
	return head + "[" + strings.ReplaceAll(rest, ".", "][") + "]"
}

// Error equivale a $this->Form->error($field): a mensagem de um campo sem controle
// próprio na tela, como o slug calculado a partir do título.
func (f Form) Error(field string) template.HTML {
	return template.HTML(f.errorHTML(field))
}
