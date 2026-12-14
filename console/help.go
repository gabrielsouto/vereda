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
		fmt.Fprintln(&text, "  --help, -h\tMostra esta ajuda")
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
	if len(args) == 0 {
		return invalid("falta o argumento mode")
	}
	switch args[0] {
	case "commands", "subcommands", "options", "--help", "-h":
		return p.completeMode(out, args)
	}
	partial := args[len(args)-1]
	args = args[:len(args)-1]
	name, rest := p.resolve(args)
	if fallback := p.defaults[name]; fallback != "" && strings.HasPrefix(partial, "-") {
		name = fallback
	}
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

// Os scripts de shell do Cake esperam uma linha com candidatos separados
// por espaço. A busca por prefixo do Vereda continua aceitando um por linha.
func (p *Program) completeMode(out io.Writer, args []string) error {
	cmd := Command{
		Arguments: []Argument{{Name: "mode", Required: true}, {Name: "command"}, {Name: "subcommand"}},
		Options:   []Option{{Name: "verbose", Short: "v", Boolean: true}, {Name: "quiet", Short: "q", Boolean: true}},
	}
	in, err := parse(cmd, args)
	if err != nil {
		return err
	}
	if in.help {
		_, err = fmt.Fprintf(out, "Uso: %s completion <commands|subcommands|options> [comando] [subcomando] [-q] [-v]\n", p.name)
		return err
	}
	if in.options["quiet"] == "true" {
		return nil
	}
	var items []string
	mode, name, sub := in.args["mode"], in.args["command"], in.args["subcommand"]
	if mode == "commands" {
		items = append(p.children(""), "completion", "help")
	} else {
		for key, command := range p.commands {
			group, suffix, _ := strings.Cut(key, " ")
			if group != name {
				continue
			}
			if mode == "subcommands" {
				if suffix != "" {
					items = append(items, suffix)
				}
				continue
			}
			child, _, _ := strings.Cut(suffix, " ")
			if sub != "" && child != sub {
				continue
			}
			items = append(items, "--help -h")
			for _, opt := range command.Options {
				label := "--" + opt.Name
				if opt.Short != "" {
					label += " -" + opt.Short
				}
				items = append(items, label)
			}
		}
	}
	slices.Sort(items)
	_, err = fmt.Fprintln(out, strings.Join(slices.Compact(items), " "))
	return err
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
