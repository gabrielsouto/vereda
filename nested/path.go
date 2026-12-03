// Package nested manipula documentos formados por map[string]any e []any,
// como os valores lidos por encoding/json sem uma struct.
package nested

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Get lê um caminho separado por pontos. Um valor nil presente conta como
// encontrado. Em listas, cada segmento é um índice decimal a partir de zero.
func Get(document any, path string) (any, bool) {
	parts, err := pathParts(path)
	if err != nil {
		return nil, false
	}
	for _, part := range parts {
		var ok bool
		document, ok = child(document, part)
		if !ok {
			return nil, false
		}
	}
	return document, true
}

// Extract coleta valores; {n} percorre listas em ordem e {s} percorre chaves
// de objetos em ordem lexical. Ramos sem o caminho pedido são ignorados.
func Extract(document any, path string) ([]any, error) {
	parts, err := pathParts(path)
	if err != nil {
		return nil, err
	}
	values := make([]any, 0)
	extract(document, parts, &values)
	return values, nil
}

func extract(document any, parts []string, values *[]any) {
	if len(parts) == 0 {
		*values = append(*values, document)
		return
	}
	switch parts[0] {
	case "{n}":
		list, _ := document.([]any)
		for _, item := range list {
			extract(item, parts[1:], values)
		}
	case "{s}":
		object, _ := document.(map[string]any)
		for _, key := range slices.Sorted(maps.Keys(object)) {
			extract(object[key], parts[1:], values)
		}
	default:
		if next, ok := child(document, parts[0]); ok {
			extract(next, parts[1:], values)
		}
	}
}

// Set devolve um documento atualizado, copiando os objetos e as listas do
// caminho. Cria chaves de objeto ausentes. Índices de lista precisam existir.
// Os ramos fora do caminho continuam compartilhados. Use caminhos literais.
func Set(document any, path string, value any) (any, error) {
	parts, err := pathParts(path)
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		if part == "{n}" || part == "{s}" {
			return nil, fmt.Errorf("nested: atualização exige caminho literal: %q", path)
		}
	}
	result, err := set(document, parts, value)
	if err != nil {
		return nil, fmt.Errorf("nested: caminho %q: %w", path, err)
	}
	return result, nil
}

func set(document any, parts []string, value any) (any, error) {
	if len(parts) == 0 {
		return value, nil
	}
	key := parts[0]
	switch current := document.(type) {
	case map[string]any:
		next, present := current[key]
		if !present {
			next = map[string]any{}
		}
		update, err := set(next, parts[1:], value)
		if err != nil {
			return nil, err
		}
		result := make(map[string]any, len(current)+1)
		maps.Copy(result, current)
		result[key] = update
		return result, nil
	case []any:
		i, valid := index(key, len(current))
		if !valid {
			return nil, fmt.Errorf("índice de lista fora dos limites: %q", key)
		}
		update, err := set(current[i], parts[1:], value)
		if err != nil {
			return nil, err
		}
		result := slices.Clone(current)
		result[i] = update
		return result, nil
	default:
		return nil, fmt.Errorf("segmento %q em um valor %T", key, current)
	}
}

func pathParts(path string) ([]string, error) {
	parts := strings.Split(path, ".")
	if slices.Contains(parts, "") {
		return nil, fmt.Errorf("nested: caminho vazio ou com segmento vazio: %q", path)
	}
	return parts, nil
}

func child(document any, key string) (any, bool) {
	switch current := document.(type) {
	case map[string]any:
		value, ok := current[key]
		return value, ok
	case []any:
		if i, ok := index(key, len(current)); ok {
			return current[i], true
		}
	}
	return nil, false
}

func index(key string, length int) (int, bool) {
	i, err := strconv.Atoi(key)
	return i, err == nil && i >= 0 && i < length && strconv.Itoa(i) == key
}
