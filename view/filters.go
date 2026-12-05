package view

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gabrielsouto/vereda/text"
)

// Filters reúne os filtros e funções que o TwigView do CakePHP oferece aos
// templates, com o mesmo nome. Em Go, o filtro do Twig vira pipeline:
//
//	Twig: {{ title|upper }}            Vereda: {{.title | upper}}
//	Twig: {{ items|join(", ") }}       Vereda: {{join ", " .items}}
//	Twig: {{ name|default("n/a") }}    Vereda: {{default "n/a" .name}}
//
// O argumento principal vem por último, para funcionar com o pipe do Go.
// Diferenças deliberadas: html/template escapa por contexto em toda saída
// (o equivalente ao filtro h do Cake é automático) e raw devolve template.HTML.
var Filters = template.FuncMap{
	// Twig core
	"upper":         strings.ToUpper,
	"lower":         strings.ToLower,
	"capitalize":    capitalize,
	"title":         titleCase,
	"trim":          strings.TrimSpace,
	"length":        length,
	"default":       defaultValue,
	"join":          join,
	"first":         first,
	"last":          last,
	"reverse":       reverse,
	"replace":       replacePairs,
	"nl2br":         nl2br,
	"striptags":     striptags,
	"json_encode":   jsonEncode,
	"number_format": numberFormat,
	"abs":           abs,
	"round":         round,
	"raw":           func(s string) template.HTML { return template.HTML(s) },
	"sprintf":       fmt.Sprintf,
	// Inflector (TwigView InflectorExtension)
	"pluralize":   text.Pluralize,
	"singularize": text.Singularize,
	"camelize":    text.Camelize,
	"underscore":  text.Underscore,
	"humanize":    text.Humanize,
	"dasherize":   text.Dasherize,
	"tableize":    text.Tableize,
	"classify":    text.Classify,
	"variable":    text.Variable,
	"slug":        text.Slug,
	// Text e Number (TwigView StringsExtension e NumberExtension)
	"truncate":       truncate,
	"tail":           tail,
	"toList":         toList,
	"toReadableSize": toReadableSize,
	"toPercentage":   toPercentage,
	// __ traduz e substitui {0}, {1}...; ligado ao tradutor em cada requisição.
	"__": func(key string, args ...any) string { return placeholders(key, args) },
}

func capitalize(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + strings.ToLower(s[size:])
}

func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		words[i] = capitalize(w)
	}
	return strings.Join(words, " ")
}

func length(v any) int {
	if s, ok := v.(string); ok {
		return utf8.RuneCountInString(s)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map, reflect.Chan:
		return rv.Len()
	}
	return 0
}

// defaultValue segue o filtro default do Twig: valor vazio, nulo ou zero
// recebe o padrão.
func defaultValue(fallback, value any) any {
	if value == nil {
		return fallback
	}
	rv := reflect.ValueOf(value)
	if rv.IsZero() || ((rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map) && rv.Len() == 0) {
		return fallback
	}
	return value
}

func items(v any) []string {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil
	}
	out := make([]string, rv.Len())
	for i := range out {
		out[i] = fmt.Sprint(rv.Index(i).Interface())
	}
	return out
}

func join(sep string, v any) string { return strings.Join(items(v), sep) }

func first(v any) any {
	if s, ok := v.(string); ok {
		r, _ := utf8.DecodeRuneInString(s)
		return string(r)
	}
	rv := reflect.ValueOf(v)
	if (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) && rv.Len() > 0 {
		return rv.Index(0).Interface()
	}
	return nil
}

func last(v any) any {
	if s, ok := v.(string); ok {
		r, _ := utf8.DecodeLastRuneInString(s)
		return string(r)
	}
	rv := reflect.ValueOf(v)
	if (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) && rv.Len() > 0 {
		return rv.Index(rv.Len() - 1).Interface()
	}
	return nil
}

func reverse(v any) any {
	if s, ok := v.(string); ok {
		r := []rune(s)
		slices.Reverse(r)
		return string(r)
	}
	out := items(v)
	slices.Reverse(out)
	return out
}

// replacePairs recebe pares de busca e troca antes do texto, como o mapa do
// filtro replace do Twig: {{replacePairs "NOME" "Lia" .msg}} ou {{.msg | replace "NOME" "Lia"}}.
func replacePairs(args ...string) (string, error) {
	if len(args)%2 == 0 {
		return "", fmt.Errorf("replace: informe pares de busca e troca seguidos do texto")
	}
	return strings.NewReplacer(args[:len(args)-1]...).Replace(args[len(args)-1]), nil
}

func nl2br(s string) template.HTML {
	return template.HTML(strings.ReplaceAll(template.HTMLEscapeString(s), "\n", "<br />\n"))
}

var tags = regexp.MustCompile(`<[^>]*>`)

func striptags(s string) string { return tags.ReplaceAllString(s, "") }

func jsonEncode(v any) (template.JS, error) {
	data, err := json.Marshal(v)
	return template.JS(data), err
}

// numberFormat segue number_format(valor, casas, ponto, milhar) do PHP/Twig.
// No pipe do Go: {{.total | number_format 2 "," "."}}.
func numberFormat(decimals int, point, thousands string, number any) (string, error) {
	value, err := toFloat(number)
	if err != nil {
		return "", err
	}
	return formatNumber(decimals, point, thousands, value), nil
}

func formatNumber(decimals int, point, thousands string, value float64) string {
	formatted := strconv.FormatFloat(math.Abs(value), 'f', decimals, 64)
	whole, frac, _ := strings.Cut(formatted, ".")
	var out strings.Builder
	if value < 0 && strings.Trim(formatted, "0.") != "" {
		out.WriteByte('-')
	}
	for i, d := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			out.WriteString(thousands)
		}
		out.WriteRune(d)
	}
	if frac != "" {
		out.WriteString(point + frac)
	}
	return out.String()
}

func abs(v any) (float64, error) {
	f, err := toFloat(v)
	return math.Abs(f), err
}

func round(precision int, v any) (float64, error) {
	f, err := toFloat(v)
	p := math.Pow(10, float64(precision))
	return math.Round(f*p) / p, err
}

// truncate segue o filtro truncate efetivo no TwigView (Jasny): corta o texto
// para caber em length com "..." no fim.
func truncate(length int, s string) string {
	r := []rune(s)
	if len(r) <= length {
		return s
	}
	return string(r[:max(length-3, 0)]) + "..."
}

// tail segue Text::tail(): mantém o final com "…" no início.
func tail(length int, s string) string {
	r := []rune(s)
	if len(r) <= length {
		return s
	}
	return "…" + string(r[len(r)-length+1:])
}

// toList segue Text::toList(): "a, b and c".
func toList(v any) string {
	list := items(v)
	if len(list) <= 1 {
		return strings.Join(list, "")
	}
	return strings.Join(list[:len(list)-1], ", ") + " and " + list[len(list)-1]
}

// toReadableSize segue Number::toReadableSize() com unidades decimais (1000).
func toReadableSize(number any) (string, error) {
	f, err := toFloat(number)
	if err != nil {
		return "", err
	}
	return readableSize(int64(f)), nil
}

func readableSize(size int64) string {
	if size < 1000 {
		if size == 1 {
			return "1 Byte"
		}
		return strconv.FormatInt(size, 10) + " Bytes"
	}
	value := float64(size)
	for _, unit := range []string{"KB", "MB", "GB"} {
		value /= 1000
		if math.Round(value*100)/100 < 1000 {
			return trimDecimals(value) + " " + unit
		}
	}
	return trimDecimals(value/1000) + " TB"
}

// trimDecimals aplica o padrão ICU #,###.## (até duas casas, sem zeros à direita).
func trimDecimals(v float64) string {
	s := formatNumber(2, ".", ",", v)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// toPercentage segue Number::toPercentage(valor, 2): "45.68%".
func toPercentage(v any) (string, error) {
	f, err := toFloat(v)
	return formatNumber(2, ".", ",", f) + "%", err
}

// toFloat aceita os tipos numéricos de Go e textos numéricos, como o PHP.
func toFloat(v any) (float64, error) {
	switch n := v.(type) {
	case string:
		return strconv.ParseFloat(strings.TrimSpace(n), 64)
	case nil:
		return 0, nil
	}
	rv := reflect.ValueOf(v)
	switch {
	case rv.CanInt():
		return float64(rv.Int()), nil
	case rv.CanUint():
		return float64(rv.Uint()), nil
	case rv.CanFloat():
		return rv.Float(), nil
	}
	return 0, fmt.Errorf("valor não numérico: %v", v)
}

var placeholder = regexp.MustCompile(`\{(\d+)\}`)

// placeholders substitui {0}, {1}... como as mensagens ICU do __() do Cake.
func placeholders(message string, args []any) string {
	return placeholder.ReplaceAllStringFunc(message, func(m string) string {
		i, _ := strconv.Atoi(m[1 : len(m)-1])
		if i < len(args) {
			return fmt.Sprint(args[i])
		}
		return m
	})
}
