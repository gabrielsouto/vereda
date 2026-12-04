package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/joho/godotenv"
)

// LocalEnv devolve uma consulta que prioriza o ambiente do processo e usa
// um arquivo .env opcional para as chaves ausentes. Nenhuma variável do
// processo é alterada, inclusive quando a leitura falha.
func LocalEnv(files fs.FS, filename string) (func(string) (string, bool), error) {
	file, err := files.Open(filename)
	if errors.Is(err, fs.ErrNotExist) {
		return os.LookupEnv, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config: %q: %w", filename, err)
	}
	defer file.Close()
	defaults, err := godotenv.Parse(file)
	if err != nil {
		// O diagnóstico do parser pode conter o valor que falhou.
		return nil, fmt.Errorf("config: %q: sintaxe .env inválida", filename)
	}
	return func(key string) (string, bool) {
		if value, ok := os.LookupEnv(key); ok {
			return value, true
		}
		value, ok := defaults[key]
		return value, ok
	}, nil
}
