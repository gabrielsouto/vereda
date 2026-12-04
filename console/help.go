package console

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

func (p *Program) printHelp(out io.Writer, name string) error {
	var text strings.Builder
	if c, ok := p.commands[name]; ok {
		fmt.Fprintf(&text, "%s\n\nUso: %s %s", c.Summary, p.name, name)
		for _, argument := range c.Arguments {
			label := argument.Name
			if argument.Repeated {
				label += "..."
			}
			if argument.Required {
				fmt.Fprintf(&text, " <%s>", label)
			} else {
				fmt.Fprintf(&text, " [%s]", label)
			}
		}
		fmt.Fprintln(&text, " [opções]")
		for _, a := range c.Arguments {
			fmt.Fprintf(&text, "  %s\t%s%s\n", a.Name, a.Help, choices(a.Choices))
		}
		for _, option := range c.Options {
			fmt.Fprintf(&text, "  --%s", option.Name)
			if option.Short != "" {
				fmt.Fprintf(&text, ", -%s", option.Short)
			}
			fmt.Fprintf(&text, "\t%s%s", option.Help, choices(option.Choices))
			if option.Default != "" {
				fmt.Fprintf(&text, " (padrão: %s)", option.Default)
			}
			fmt.Fprintln(&text)
		}
		fmt.Fprintln(&text, "  --help\tMostra esta ajuda")
	} else {
		if name != "" && !p.groups[name] {
			return invalid("comando desconhecido %q", name)
		}
		command := strings.TrimSpace(p.name + " " + name)
		fmt.Fprintf(&text, "Uso: %s <comando>\n\nComandos:\n", command)
		for _, child := range p.children(name) {
			fmt.Fprintf(&text, "  %s\n", child)
		}
		if name == "" {
			fmt.Fprintln(&text, "  help\n  completion")
		}
	}
	_, err := io.WriteString(out, text.String())
	return err
}

func choices(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return " (" + strings.Join(values, ", ") + ")"
}

func (p *Program) complete(out io.Writer, args []string) error {
	var partial string
	if len(args) > 0 {
		partial = args[len(args)-1]
		args = args[:len(args)-1]
	}
	name, rest := p.resolve(args)
	candidates := p.children(name)
	if command, exists := p.commands[name]; exists {
		candidates = commandCandidates(command, rest, partial)
	} else if len(rest) > 0 {
		return nil
	} else if name == "" {
		candidates = append(candidates, "help", "completion")
	}
	slices.Sort(candidates)
	for _, candidate := range slices.Compact(candidates) {
		if strings.HasPrefix(candidate, partial) {
			if _, err := fmt.Fprintln(out, candidate); err != nil {
				return err
			}
		}
	}
	return nil
}

func commandCandidates(command Command, tokens []string, partial string) []string {
	in, err := scan(command, tokens)
	if err != nil || in.help {
		return nil
	}
	if in.pending != "" {
		return optionCandidates(command.Options, in.pending)
	}
	if strings.HasPrefix(partial, "--") && !in.literal {
		name, _, hasValue := strings.Cut(strings.TrimPrefix(partial, "--"), "=")
		if hasValue {
			values := optionCandidates(command.Options, name)
			for i, value := range values {
				values[i] = "--" + name + "=" + value
			}
			return values
		}
		out := []string{"--help"}
		for _, option := range command.Options {
			out = append(out, "--"+option.Name)
		}
		return out
	}
	if strings.HasPrefix(partial, "-") && !in.literal {
		out := []string{"-h"}
		for _, option := range command.Options {
			if option.Short != "" {
				out = append(out, "-"+option.Short)
			}
		}
		return out
	}
	if in.position < len(command.Arguments) {
		return slices.Clone(command.Arguments[in.position].Choices)
	}
	return nil
}

func optionCandidates(options []Option, name string) []string {
	for _, option := range options {
		if option.Name == name {
			if option.Boolean && len(option.Choices) == 0 {
				return []string{"true", "false"}
			}
			return slices.Clone(option.Choices)
		}
	}
	return nil
}
