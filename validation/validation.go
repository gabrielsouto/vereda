// Package validation aplica regras a dados tipados e reúne mensagens por campo.
package validation

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// Errors mapeia campo → regra → mensagem, como {"title": {"_empty": "..."}} no Cake.
// Uma Table devolve Errors como error quando a entidade não pode ser salva.
type Errors map[string]map[string]string

func (e Errors) Add(field, rule, message string) {
	if e[field] == nil {
		e[field] = map[string]string{}
	}
	e[field][rule] = message
}

// Err devolve nil quando não há erros, para a action poder usar `if err != nil`.
func (e Errors) Err() error {
	if len(e) == 0 {
		return nil
	}
	return e
}

func (e Errors) Error() string {
	fields := make([]string, 0, len(e))
	for field := range e {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	return "validação falhou em " + strings.Join(fields, ", ")
}

// Field recebe um campo do corpo JSON e registra se ele veio, se veio null ou
// se veio com tipo incompatível. É o que requirePresence(), notEmptyString() e
// integer() do Cake precisam saber sobre os dados da requisição.
type Field[T any] struct {
	Value   T
	Present bool
	Null    bool
	Invalid bool
}

// SetFormValue recebe o texto de um campo de formulário HTML. Como no Cake, a
// string vazia conta como campo vazio, e números chegam como texto ("7").
func (f *Field[T]) SetFormValue(s string) {
	*f = Field[T]{Present: true}
	if s == "" {
		f.Null = true
		return
	}
	switch v := any(&f.Value).(type) {
	case *string:
		*v = s
	case *int64:
		n, err := strconv.ParseInt(s, 10, 64)
		*v, f.Invalid = n, err != nil
	case *bool:
		*v, f.Invalid = parseBoolean(s)
	default:
		f.Invalid = json.Unmarshal([]byte(s), &f.Value) != nil
	}
}

// parseBoolean aceita o que a regra boolean() do Cake aceita: true, false,
// 1, 0, "1" e "0". O checkbox do FormHelper envia "1" e o oculto "0".
func parseBoolean(s string) (value, invalid bool) {
	switch s {
	case "1", "true":
		return true, false
	case "0", "false":
		return false, false
	}
	return false, true
}

func (f *Field[T]) UnmarshalJSON(data []byte) error {
	*f = Field[T]{Present: true}
	if bytes.Equal(data, []byte("null")) {
		f.Null = true
		return nil
	}
	if v, ok := any(&f.Value).(*bool); ok {
		raw := string(data)
		if raw == `"1"` || raw == `"0"` {
			raw = raw[1:2]
		}
		*v, f.Invalid = parseBoolean(raw)
		return nil
	}
	// Um tipo errado vira erro de validação do campo, não erro da requisição inteira.
	if json.Unmarshal(data, &f.Value) != nil {
		f.Invalid = true
	}
	return nil
}

// IDs recebe uma lista de ids de um <select multiple>, como o campo
// articles._ids que o FormHelper do Cake gera para uma associação belongsToMany.
// O Cake acompanha o select com um campo oculto vazio, para que desmarcar
// todas as opções ainda envie o campo; aqui ele marca Present.
type IDs struct {
	Values  []int64
	Present bool
	Invalid bool
}

func (f *IDs) SetFormValues(values []string) {
	*f = IDs{Present: true, Values: []int64{}}
	for _, s := range values {
		if s == "" {
			continue
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			f.Invalid = true
			continue
		}
		f.Values = append(f.Values, n)
	}
}

func (f *IDs) UnmarshalJSON(data []byte) error {
	*f = IDs{Present: true}
	if json.Unmarshal(data, &f.Values) != nil {
		f.Invalid = true
	}
	return nil
}
