package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// LocalEnv devolve uma consulta que prioriza o ambiente do processo e usa
// um arquivo .env opcional para as chaves ausentes. Nenhuma variável do
// processo é alterada, inclusive quando a leitura falha.
func LocalEnv(files fs.FS, filename string) (func(string) (string, bool), error) {
	data, err := fs.ReadFile(files, filename)
	if errors.Is(err, fs.ErrNotExist) {
		return os.LookupEnv, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config: %q: %w", filename, err)
	}
	defaults := make(envValues)
	lines := strings.NewReplacer("\r\n", "\n", "\n\r", "\n", "\r", "\n").Replace(string(data))
	for i, line := range strings.Split(lines, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, raw, ok := strings.Cut(strings.TrimPrefix(line, "export"), "=")
		key = strings.TrimSpace(key)
		if !ok || !validKey(key) || strings.ContainsRune(raw, 0) {
			return nil, fmt.Errorf("config: %q linha %d: sintaxe .env inválida", filename, i+1)
		}
		value, err := defaults.parse(strings.TrimSpace(raw))
		if err != nil {
			return nil, fmt.Errorf("config: %q linha %d: %w", filename, i+1, err)
		}
		defaults[key] = value
	}
	return func(key string) (string, bool) {
		if value, ok := os.LookupEnv(key); ok {
			return value, true
		}
		value, ok := defaults[key]
		return value.text, ok
	}, nil
}

// O loader do Cake expande referências antes de publicar valores via
// putenv. Um booleano interpolado entre aspas conserva a grafia textual.
type envValue struct {
	text    string
	boolean bool
}

type envValues map[string]envValue

var (
	envKey       = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
	envReference = regexp.MustCompile(`\$\{([^}]*)\}`)
	envNumber    = regexp.MustCompile(`^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)
	envEscapes   = strings.NewReplacer(`\n`, "\n", `\t`, "\t", `\"`, `"`, `\'`, "'")
)

func validKey(s string) bool {
	return envKey.MatchString(s) && strings.Trim(s, "_") != ""
}

func (values envValues) parse(raw string) (envValue, error) {
	if len(raw) > 0 && (raw[0] == '"' || raw[0] == '\'') {
		for i := 1; i < len(raw); i++ {
			if raw[i] == '\\' {
				i++
			} else if raw[i] == raw[0] {
				text := envEscapes.Replace(raw[1:i])
				if raw[0] == '\'' {
					return envValue{text: text}, nil
				}
				return values.expand(text, true)
			}
		}
		return envValue{}, errors.New("aspas sem fechamento no .env")
	}
	raw, _, _ = strings.Cut(raw, " #")
	raw = strings.TrimSpace(raw)
	if raw == "null" || strings.HasPrefix(raw, "#") {
		return envValue{}, nil
	}
	switch strings.ToLower(raw) {
	case "true", "yes":
		return envValue{text: "1", boolean: true}, nil
	case "false", "no":
		return envValue{boolean: true}, nil
	}
	if envNumber.MatchString(raw) {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
			return envValue{text: strconv.FormatInt(n, 10)}, nil
		}
		if n, err := strconv.ParseFloat(raw, 64); err == nil {
			return envValue{text: strconv.FormatFloat(n, 'g', 14, 64)}, nil
		}
	}
	return values.expand(raw, false)
}

func (values envValues) expand(text string, quoted bool) (envValue, error) {
	matches := envReference.FindAllStringSubmatchIndex(text, -1)
	var out strings.Builder
	start := 0
	for _, m := range matches {
		value, err := values.resolve(text[m[2]:m[3]])
		if err != nil {
			return envValue{}, err
		}
		if !quoted && m[0] == 0 && m[1] == len(text) {
			return value, nil
		}
		out.WriteString(text[start:m[0]])
		if value.boolean && (quoted || len(matches) > 1) {
			out.WriteString(strconv.FormatBool(value.text != ""))
		} else {
			out.WriteString(value.text)
		}
		start = m[1]
	}
	out.WriteString(text[start:])
	return envValue{text: out.String()}, nil
}

func (values envValues) resolve(expr string) (envValue, error) {
	op := strings.IndexAny(expr, "-=")
	if op < 0 {
		if value, ok := values[expr]; ok {
			return value, nil
		}
		return envValue{}, errors.New("referência indefinida no .env")
	}
	name, checkEmpty := strings.CutSuffix(expr[:op], ":")
	name = strings.TrimSpace(name)
	if !validKey(name) {
		return envValue{}, errors.New("referência inválida no .env")
	}
	value, ok := values[name]
	if ok && (!checkEmpty || value.text != "" && value.text != "0") {
		return value, nil
	}
	fallback, err := values.parse(strings.TrimSpace(expr[op+1:]))
	if err == nil && checkEmpty && expr[op] == '=' {
		values[name] = fallback
	}
	return fallback, err
}
