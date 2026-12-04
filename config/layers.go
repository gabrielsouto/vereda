// Package config carrega configurações da aplicação em camadas tipadas.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
)

// Layer aplica uma fonte de configuração ou uma validação à configuração.
type Layer[T any] struct {
	Name  string
	Apply func(*T) error
}

// Load aplica as camadas na ordem declarada, a partir do valor zero de T.
// Se uma camada falhar, devolve um erro e o valor zero.
func Load[T any](layers ...Layer[T]) (T, error) {
	var value T
	for _, layer := range layers {
		if layer.Apply == nil {
			var zero T
			return zero, fmt.Errorf("config: camada %q sem função", layer.Name)
		}
		if err := layer.Apply(&value); err != nil {
			var zero T
			return zero, fmt.Errorf("config: camada %q: %w", layer.Name, err)
		}
	}
	return value, nil
}

// JSON lê um objeto de configuração. Campos ausentes conservam o valor da
// camada anterior. Campos desconhecidos e conteúdo após o objeto geram erro.
func JSON[T any](files fs.FS, filename string) Layer[T] {
	return jsonLayer[T](files, filename, false)
}

// OptionalJSON preserva a configuração anterior quando o arquivo não existe.
// Um arquivo presente segue as mesmas regras de validação de JSON.
func OptionalJSON[T any](files fs.FS, filename string) Layer[T] {
	return jsonLayer[T](files, filename, true)
}

func jsonLayer[T any](files fs.FS, filename string, optional bool) Layer[T] {
	return Layer[T]{Name: filename, Apply: func(target *T) error {
		file, err := files.Open(filename)
		if optional && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer file.Close()
		decoder := json.NewDecoder(file)
		var document json.RawMessage
		if err := decoder.Decode(&document); err != nil {
			return err
		}
		if document[0] != '{' {
			return errors.New("esperava um objeto JSON")
		}
		if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
			return errors.New("conteúdo após o objeto JSON")
		}
		fields := json.NewDecoder(bytes.NewReader(document))
		fields.DisallowUnknownFields()
		return fields.Decode(target)
	}}
}
