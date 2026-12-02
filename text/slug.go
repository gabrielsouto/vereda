// Package text reúne utilitários de texto, como o Cake\Utility\Text do CakePHP.
package text

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Letras que a decomposição Unicode não separa em base + acento.
// O transliterador Latin-ASCII do ICU, usado pelo Cake, troca estas por ASCII.
var latinASCII = strings.NewReplacer(
	"ß", "ss", "ẞ", "SS", "æ", "ae", "Æ", "AE", "œ", "oe", "Œ", "OE",
	"ø", "o", "Ø", "O", "ł", "l", "Ł", "L", "đ", "d", "Đ", "D",
	"ð", "d", "Ð", "D", "þ", "th", "Þ", "TH",
	"©", "(C)", "®", "(R)", "¼", " 1/4", "½", " 1/2", "¾", " 3/4",
)

// Slug segue Text::slug() do CakePHP 5 com as opções padrão: translitera para
// ASCII, troca cada sequência de caracteres que não são letra nem dígito por "-"
// e remove os hífens das pontas. "Roteiro da Água!" vira "Roteiro-da-Agua".
//
// A transliteração cobre o alfabeto latino. Como no Cake, os demais caracteres
// entre U+0080 e U+7FFF são descartados.
func Slug(s string) string {
	var b strings.Builder
	pendingDash := false
	for _, r := range norm.NFD.String(latinASCII.Replace(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			// Acento separado pela decomposição: "á" chega aqui como "a" + "´".
		case unicode.IsSpace(r) || unicode.IsPunct(r):
			// O Latin-ASCII troca espaços e pontuação tipográfica (’ – «) por ASCII,
			// que o Text::slug transforma em separador.
			pendingDash = true
		case r >= 0x80 && r <= 0x7fff:
			// Removido pelo filtro [\u0080-翿] do transliterador do Cake.
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if pendingDash && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingDash = false
			b.WriteRune(r)
		default:
			pendingDash = true
		}
	}
	return b.String()
}
