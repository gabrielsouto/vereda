package console

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }
func invalid(format string, args ...any) error {
	return &usageError{fmt.Sprintf(format, args...)}
}

// O sublinhado acompanha nomes do Cake como cache clear_all e schema_cache.
var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

func validate(c Command) error {
	words := strings.Split(c.Name, " ")
	if c.Run == nil || words[0] == "help" || words[0] == "completion" {
		return fmt.Errorf("console: comando inválido %q", c.Name)
	}
	for _, word := range words {
		if !identifier.MatchString(word) {
			return fmt.Errorf("console: nome inválido %q", c.Name)
		}
	}
	names := make(map[string]bool)
	optional := false
	for _, argument := range c.Arguments {
		if !identifier.MatchString(argument.Name) || names[argument.Name] || (optional && argument.Required) {
			return fmt.Errorf("console: argumento inválido %q em %q", argument.Name, c.Name)
		}
		names[argument.Name] = true
		optional = !argument.Required
	}
	clear(names)
	for _, option := range c.Options {
		if !identifier.MatchString(option.Name) || option.Name == "help" || names[option.Name] {
			return fmt.Errorf("console: opção inválida %q em %q", option.Name, c.Name)
		}
		if option.Default != "" && !validValue(option, option.Default) {
			return fmt.Errorf("console: padrão inválido para --%s", option.Name)
		}
		names[option.Name] = true
	}
	return nil
}

func validValue(option Option, value string) bool {
	if option.Boolean && value != "true" && value != "false" {
		return false
	}
	return len(option.Choices) == 0 || slices.Contains(option.Choices, value)
}

type input struct {
	args, options map[string]string
	position      int
	literal, help bool
	pending       string
}

func parse(command Command, tokens []string) (input, error) {
	in, err := scan(command, tokens)
	if err != nil || in.help {
		return in, err
	}
	if in.pending != "" {
		return in, invalid("a opção --%s exige um valor", in.pending)
	}
	for _, argument := range command.Arguments[in.position:] {
		if argument.Required {
			return in, invalid("falta o argumento %s", argument.Name)
		}
	}
	return in, nil
}

// scan é usado também pela completion, que aceita entrada ainda incompleta.
func scan(command Command, tokens []string) (input, error) {
	in := input{args: make(map[string]string), options: make(map[string]string)}
	schema := make(map[string]Option)
	for _, option := range command.Options {
		schema[option.Name] = option
		in.options[option.Name] = option.Default
	}
	for _, token := range tokens {
		if in.pending != "" {
			option := schema[in.pending]
			if strings.HasPrefix(token, "--") || !validValue(option, token) {
				return in, invalid("valor inválido para --%s: %q", option.Name, token)
			}
			in.options[option.Name] = token
			in.pending = ""
			continue
		}
		if !in.literal {
			switch token {
			case "--help", "-h":
				in.help = true
				return in, nil
			case "--":
				in.literal = true
				continue
			}
			if flag, ok := strings.CutPrefix(token, "--"); ok {
				name, value, supplied := strings.Cut(flag, "=")
				option, exists := schema[name]
				if !exists {
					return in, invalid("opção desconhecida --%s", name)
				}
				if !supplied && !option.Boolean {
					in.pending = name
					continue
				}
				if !supplied {
					value = "true"
				}
				if !validValue(option, value) {
					return in, invalid("valor inválido para --%s: %q", name, value)
				}
				in.options[name] = value
				continue
			}
		}
		if in.position == len(command.Arguments) {
			return in, invalid("argumento inesperado %q", token)
		}
		argument := command.Arguments[in.position]
		if len(argument.Choices) > 0 && !slices.Contains(argument.Choices, token) {
			return in, invalid("valor inválido para %s: %q", argument.Name, token)
		}
		in.args[argument.Name] = token
		in.position++
	}
	return in, nil
}
