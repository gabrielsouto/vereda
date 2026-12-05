package text

import (
	"strings"
	"unicode"
)

// Underscore converte CamelCase em camel_case, como Inflector::underscore().
func Underscore(name string) string { return delimit(name, '_') }

// Dasherize converte CamelCase ou camel_case em camel-case, como
// Inflector::dasherize().
func Dasherize(name string) string {
	return strings.ReplaceAll(delimit(name, '-'), "_", "-")
}

// Humanize troca sublinhados por espaços e põe a inicial de cada palavra em
// maiúscula: posts_tags vira "Posts Tags", como Inflector::humanize().
func Humanize(name string) string {
	words := strings.Split(name, "_")
	for i, word := range words {
		words[i] = upperInitial(word)
	}
	return strings.Join(words, " ")
}

// Tableize dá o nome de tabela de uma classe: UserProfile vira user_profiles.
func Tableize(name string) string { return Pluralize(Underscore(name)) }

// Classify dá o nome de classe de uma tabela: user_profiles vira UserProfile.
func Classify(name string) string { return Camelize(Singularize(name)) }

// Variable dá o nome de variável em lowerCamelCase: user_profile vira userProfile.
func Variable(name string) string {
	camel := Camelize(Underscore(name))
	for i, r := range camel {
		return string(unicode.ToLower(r)) + camel[i+len(string(r)):]
	}
	return camel
}

// delimit separa as palavras de um identificador CamelCase com sep. Segue a
// regra do Cake ((?<=\w)([A-Z])): toda maiúscula precedida de letra, dígito
// ou sublinhado recebe o separador, inclusive dentro de siglas.
func delimit(name string, sep rune) string {
	var out strings.Builder
	runes := []rune(name)
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 && isWord(runes[i-1]) {
				out.WriteRune(sep)
			}
			out.WriteRune(unicode.ToLower(r))
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
