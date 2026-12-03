// Package i18n reúne catálogos de mensagens e formatação por idioma.
package i18n

import (
	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Message guarda uma tradução ou suas formas de plural.
type Message struct {
	Text    string
	Plurals map[plural.Form]string
}

// Catalog é indexado por idioma, domínio e identificador da mensagem.
type Catalog map[language.Tag]map[string]map[string]Message

// Translator usa o idioma pedido, seus pais e o idioma de fallback.
// Mantenha o catálogo como configuração de leitura após montá-lo.
type Translator struct {
	Catalog  Catalog
	Locale   language.Tag
	Fallback language.Tag
}

func (t Translator) lookup(domain, key string) (Message, language.Tag, bool) {
	for _, start := range []language.Tag{t.Locale, t.Fallback} {
		for lang := start; ; lang = lang.Parent() {
			if entry, ok := t.Catalog[lang][domain][key]; ok {
				return entry, lang, true
			}
			if lang == language.Und {
				break
			}
		}
	}
	return Message{}, language.Und, false
}

// Text traduz a mensagem e formata argumentos com a sintaxe do fmt.
func (t Translator) Text(domain, key string, args ...any) string {
	entry, _, ok := t.lookup(domain, key)
	if !ok {
		return key
	}
	if len(args) == 0 {
		return entry.Text
	}
	return message.NewPrinter(t.Locale).Sprintf(entry.Text, args...)
}

// Count traduz a mensagem segundo a regra de plural do idioma da tradução.
// O número é apresentado no idioma solicitado.
func (t Translator) Count(domain, key string, count int) string {
	entry, lang, ok := t.lookup(domain, key)
	if !ok {
		return key
	}
	magnitude := uint(count)
	if count < 0 {
		magnitude = -magnitude
	}
	i := int(magnitude)
	if i < 0 {
		i = int(magnitude % 10_000_000)
	}
	form := plural.Cardinal.MatchPlural(lang, i, 0, 0, 0, 0)
	format := entry.Plurals[form]
	if format == "" {
		format = entry.Plurals[plural.Other]
	}
	if format == "" {
		return entry.Text
	}
	return message.NewPrinter(t.Locale).Sprintf(format, count)
}
