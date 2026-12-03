package form

import (
	"context"
	"regexp"
	"unicode/utf8"

	"github.com/gabrielsouto/vereda/validation"
	"github.com/gabrielsouto/vereda/view"
	"github.com/gabrielsouto/vereda/web"
)

type Sender struct {
	Name  validation.Field[string] `json:"name"`
	Email validation.Field[string] `json:"email"`
}

type ContactInput struct {
	Sender  validation.Field[Sender] `json:"sender"`
	Message validation.Field[string] `json:"message"`
}

type ContactReceipt struct {
	Sender       ContactSender `json:"sender"`
	MessageChars int           `json:"message_chars"`
}

type ContactSender struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

var contactEmail = regexp.MustCompile(`^[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

var contactSchema = web.FormSchema[ContactInput]{
	web.BindObject("sender", func(in *ContactInput) *validation.Field[Sender] { return &in.Sender }, web.FormSchema[Sender]{
		web.BindField("name", func(sender *Sender) *validation.Field[string] { return &sender.Name }),
		web.BindField("email", func(sender *Sender) *validation.Field[string] { return &sender.Email }),
	}),
	web.BindField("message", func(in *ContactInput) *validation.Field[string] { return &in.Message }),
}

func contactText(empty string, rules ...validation.ValueRule[string]) validation.FieldRules[string] {
	return validation.FieldRules[string]{
		RequiredOnCreate: "Campo obrigatório",
		NotEmpty:         empty,
		Empty:            func(value string) bool { return value == "" },
		TypeRule:         "scalar",
		TypeMessage:      "Informe um texto",
		StopOnFailure:    true,
		Rules:            rules,
	}
}

var senderValidator = validation.Validator[Sender]{
	validation.ForField("name", func(sender Sender) validation.Field[string] { return sender.Name }, contactText("Informe seu nome")),
	validation.ForField("email", func(sender Sender) validation.Field[string] { return sender.Email }, contactText("Informe seu e-mail",
		validation.ValueRule[string]{Name: "email", Message: "Informe um e-mail válido", Accept: contactEmail.MatchString},
	)),
}

var contactValidator = validation.Validator[ContactInput]{
	validation.Nested("sender", func(in ContactInput) validation.Field[Sender] { return in.Sender },
		validation.FieldRules[Sender]{
			RequiredOnCreate: "Informe o remetente",
			NotEmpty:         "Informe o remetente",
			TypeRule:         "object",
			TypeMessage:      "Informe um objeto",
		}, senderValidator),
	validation.ForField("message", func(in ContactInput) validation.Field[string] { return in.Message },
		contactText("Informe a mensagem",
			validation.ValueRule[string]{
				Name: "minLength", Message: "A mensagem precisa de pelo menos 10 caracteres",
				Accept: func(value string) bool { return utf8.RuneCountInString(value) >= 10 },
			},
			validation.ValueRule[string]{
				Name: "maxLength", Message: "A mensagem pode ter no máximo 500 caracteres",
				Accept: func(value string) bool { return utf8.RuneCountInString(value) <= 500 },
			},
		)),
}

// Contact cria a prévia do recibo com os dados fictícios enviados ao CMS.
func Contact(views *view.View) web.StandaloneForm[ContactInput, ContactReceipt] {
	return web.StandaloneForm[ContactInput, ContactReceipt]{
		Schema:   contactSchema,
		View:     views,
		Template: "Contacts/index",
		FormAction: web.FormAction[ContactInput, ContactReceipt]{
			Validate: contactValidator,
			Process:  contactReceipt,
		},
	}
}

func contactReceipt(_ context.Context, in ContactInput) (ContactReceipt, error) {
	return ContactReceipt{
		Sender: ContactSender{
			Name:  in.Sender.Value.Name.Value,
			Email: in.Sender.Value.Email.Value,
		},
		MessageChars: utf8.RuneCountInString(in.Message.Value),
	}, nil
}
