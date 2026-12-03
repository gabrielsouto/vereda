package text

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type noun struct {
	singular string
	plural   string
}

var irregularNouns = []noun{
	{"person", "people"}, {"child", "children"}, {"man", "men"}, {"woman", "women"},
	{"mouse", "mice"}, {"goose", "geese"}, {"tooth", "teeth"}, {"foot", "feet"},
	{"analysis", "analyses"}, {"axis", "axes"}, {"index", "indexes"}, {"matrix", "matrices"},
	{"status", "statuses"}, {"alias", "aliases"}, {"bus", "buses"}, {"quiz", "quizzes"},
	{"movie", "movies"}, {"tie", "ties"}, {"pie", "pies"},
}

var invariantNouns = []string{"data", "deer", "equipment", "fish", "information", "moose", "news", "series", "sheep", "species"}

// Pluralize aplica as convenções inglesas de nomes do framework à última
// palavra de um identificador separado por sublinhados.
func Pluralize(name string) string { return inflect(name, true) }

// Singularize aplica as formas regulares e o dicionário de exceções às
// convenções inglesas, por exemplo people → person e blog_categories → blog_category.
func Singularize(name string) string { return inflect(name, false) }

func inflect(name string, plural bool) string {
	boundary := strings.LastIndexByte(name, '_') + 1
	prefix, word := name[:boundary], name[boundary:]
	lower := strings.ToLower(word)
	if lower == "" || slices.Contains(invariantNouns, lower) {
		return name
	}
	result := inflectedNoun(lower, plural)
	if result == lower {
		return name
	}
	if word == strings.ToUpper(word) {
		result = strings.ToUpper(result)
	} else if word == upperInitial(lower) {
		result = upperInitial(result)
	} else if word != lower {
		// Retém o prefixo de nomes como BlogCategory ao aplicar um sufixo.
		i := 0
		for i < len(lower) && i < len(result) && lower[i] == result[i] {
			i++
		}
		if len(word) == len(lower) && i > 0 && (i == len(word) || utf8.RuneStart(word[i])) &&
			(i == len(result) || utf8.RuneStart(result[i])) {
			result = word[:i] + result[i:]
		}
	}
	return prefix + result
}

func inflectedNoun(word string, plural bool) string {
	for _, pair := range irregularNouns {
		if word == pair.singular || word == pair.plural {
			if plural {
				return pair.plural
			}
			return pair.singular
		}
	}
	if plural {
		switch {
		case len(word) > 1 && strings.HasSuffix(word, "y") && strings.ContainsRune("bcdfghjklmnpqrstvwxyz", rune(word[len(word)-2])):
			return strings.TrimSuffix(word, "y") + "ies"
		case hasSuffix(word, "ss", "sh", "ch", "x", "zz"):
			return word + "es"
		case strings.HasSuffix(word, "s"):
			return word
		default:
			return word + "s"
		}
	}
	switch {
	case strings.HasSuffix(word, "ies"):
		return strings.TrimSuffix(word, "ies") + "y"
	case hasSuffix(word, "sses", "shes", "ches", "xes", "zzes"):
		return strings.TrimSuffix(word, "es")
	case strings.HasSuffix(word, "s") && !hasSuffix(word, "ss", "us", "is"):
		return strings.TrimSuffix(word, "s")
	default:
		return word
	}
}

func hasSuffix(word string, suffixes ...string) bool {
	return slices.ContainsFunc(suffixes, func(suffix string) bool {
		return strings.HasSuffix(word, suffix)
	})
}

// Camelize transforma um nome separado por sublinhados, como user_id em
// UserId. A primeira letra de cada palavra é tratada como um rune Unicode.
func Camelize(name string) string {
	var result strings.Builder
	for _, word := range strings.Split(name, "_") {
		result.WriteString(upperInitial(word))
	}
	return result.String()
}

func upperInitial(word string) string {
	if word == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(word)
	return string(unicode.ToUpper(r)) + word[size:]
}
