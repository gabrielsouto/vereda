// Package console registra e executa comandos com entrada e saída injetáveis.
package console

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"runtime/debug"
	"slices"
	"strings"
)

const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// Streams contém os canais de um comando. Canais de saída nil são descartados.
type Streams struct {
	In       io.Reader
	Out, Err io.Writer
}

type Argument struct {
	Name, Help string
	Required   bool
	Repeated   bool // Permite repetir apenas o último argumento.
	Choices    []string
}

type Option struct {
	Name, Help, Default string
	Short               string // Letra única, sem hífen, para o nome abreviado.
	Boolean             bool
	Choices             []string
}

// Command descreve uma ação e seu contrato de entrada. Um nome com espaços,
// como "catalog list", cria os grupos intermediários do comando.
type Command struct {
	Name, Summary string
	Arguments     []Argument
	Options       []Option
	Run           func(context.Context, *Invocation) error
}

// Program é um registro de comandos. Termine o registro antes de executar.
type Program struct {
	name     string
	commands map[string]Command
	groups   map[string]bool
	defaults map[string]string
	panicReporter func(context.Context,any,[]byte)
}

func New(name string) *Program {
	return &Program{name: name, commands: make(map[string]Command), groups: make(map[string]bool), defaults: make(map[string]string)}
}

// DefaultSubcommand permite omitir o último nome de um comando registrado.
// Por exemplo, "routes list" atende também "routes" e "routes --sort".
func (p *Program) DefaultSubcommand(name string) error {
	pos := strings.LastIndexByte(name, ' ')
	if _, ok := p.commands[name]; !ok || pos < 1 {
		return fmt.Errorf("console: subcomando desconhecido %q", name)
	}
	if previous := p.defaults[name[:pos]]; previous != "" {
		return fmt.Errorf("console: subcomando padrão já registrado %q", previous)
	}
	p.defaults[name[:pos]] = name
	return nil
}

func (p *Program) Register(command Command) error {
	if err := validate(command); err != nil {
		return err
	}
	if _, exists := p.commands[command.Name]; exists || p.groups[command.Name] {
		return fmt.Errorf("console: nome de comando duplicado %q", command.Name)
	}
	parents := groupNames(command.Name)
	for _, parent := range parents {
		if _, exists := p.commands[parent]; exists {
			return fmt.Errorf("console: %q já é um comando", parent)
		}
	}
	command.Arguments = slices.Clone(command.Arguments)
	for i := range command.Arguments {
		command.Arguments[i].Choices = slices.Clone(command.Arguments[i].Choices)
	}
	command.Options = slices.Clone(command.Options)
	for i := range command.Options {
		command.Options[i].Choices = slices.Clone(command.Options[i].Choices)
	}
	for _, parent := range parents {
		p.groups[parent] = true
	}
	p.commands[command.Name] = command
	return nil
}

func groupNames(name string) []string {
	var prefix []string
	for i, c := range name {
		if c == ' ' {
			prefix = append(prefix, name[:i])
		}
	}
	return prefix
}

type session struct {
	in       *bufio.Reader
	out, err io.Writer
}

// Invocation é uma execução, com argumentos e opções já validados.
type Invocation struct {
	program  *Program
	session  *session
	args     map[string]string
	options  map[string]string
	repeated []string
}

func (i *Invocation) Argument(name string) string { return i.args[name] }

// Repeated devolve os valores do último argumento quando declarado repetível.
func (i *Invocation) Repeated() []string        { return slices.Clone(i.repeated) }
func (i *Invocation) Option(name string) string { return i.options[name] }
func (i *Invocation) Bool(name string) bool     { return i.options[name] == "true" }
func (i *Invocation) Out() io.Writer            { return i.session.out }
func (i *Invocation) Err() io.Writer            { return i.session.err }

// Call executa outro comando com a mesma entrada e saída e devolve seu erro.
func (i *Invocation) Call(ctx context.Context, args ...string) error {
	return i.program.invoke(ctx, i.session, args)
}

// Ask escreve uma pergunta e lê uma linha. Uma última linha sem quebra é aceita.
func (i *Invocation) Ask(prompt string) (string, error) {
	if _, err := io.WriteString(i.Out(), prompt); err != nil {
		return "", err
	}
	value, err := i.session.in.ReadString('\n')
	if errors.Is(err, io.EOF) && len(value) > 0 {
		err = nil
	}
	return strings.TrimSpace(value), err
}

// ExecuteCLI devolve o status do processo como o bin/cake. Tanto um erro
// de uso quanto uma falha de execução encerram o programa com código 1.
func (p *Program) ExecuteCLI(ctx context.Context, args []string, streams Streams) int {
	if p.Execute(ctx, args, streams) != ExitOK {
		return ExitError
	}
	return ExitOK
}

// Execute é a entrada programática. Erros de uso e falhas da ação têm códigos
// de saída distintos. Execute preserva a saída dos comandos encadeados.
func (p *Program) Execute(ctx context.Context, args []string, streams Streams) (code int) {
	if streams.In == nil {
		streams.In = strings.NewReader("")
	}
	if streams.Out == nil {
		streams.Out = io.Discard
	}
	if streams.Err == nil {
		streams.Err = io.Discard
	}
	defer func(){if value:=recover();value!=nil{code=ExitError;fmt.Fprintln(streams.Err,"falha interna do comando");p.reportPanic(ctx,value)}}()
	s := &session{bufio.NewReader(streams.In), streams.Out, streams.Err}
	if err := p.invoke(ctx, s, args); err != nil {
		fmt.Fprintln(s.err, err)
		var syntax *usageError
		if errors.As(err, &syntax) {
			return ExitUsage
		}
		return ExitError
	}
	return ExitOK
}

func (p *Program) invoke(ctx context.Context, s *session, args []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(args) > 0 {
		switch args[0] {
		case "completion":
			return p.complete(s.out, args[1:])
		case "help":
			return p.printHelp(s.out, strings.Join(args[1:], " "))
		}
	}
	name, rest := p.resolve(args)
	if fallback := p.defaults[name]; fallback != "" && (len(rest) == 0 || strings.HasPrefix(rest[0], "-")) {
		name = fallback
	}
	if command, ok := p.commands[name]; ok {
		parsed, err := parse(command, rest)
		if err != nil {
			return err
		}
		if parsed.help {
			return p.printHelp(s.out, name)
		}
		return command.Run(ctx, &Invocation{p, s, parsed.args, parsed.options, parsed.repeated})
	}
	if len(rest) == 0 || (len(rest) == 1 && (rest[0] == "--help" || rest[0] == "-h")) {
		return p.printHelp(s.out, name)
	}
	return invalid("comando desconhecido %q", strings.Join(args, " "))
}

func (p *Program) resolve(args []string) (name string, rest []string) {
	for i, word := range args {
		next := strings.TrimSpace(name + " " + word)
		if _, command := p.commands[next]; command {
			return next, args[i+1:]
		}
		if !p.groups[next] {
			return name, args[i:]
		}
		name = next
	}
	return name, nil
}

func (p *Program) children(group string) []string {
	result := make(map[string]bool)
	prefix := group
	if group != "" {
		prefix += " "
	}
	for name := range p.commands {
		if suffix, ok := strings.CutPrefix(name, prefix); ok {
			child, _, _ := strings.Cut(suffix, " ")
			result[child] = true
		}
	}
	return slices.Sorted(maps.Keys(result))
}

 // OnPanic installs a private diagnostic sink during bootstrap. Recovered
 // command panics produce only a generic message in the console.
 func(p *Program) OnPanic(report func(context.Context,any,[]byte)){p.panicReporter=report}
 func(p *Program) reportPanic(ctx context.Context,value any){
  if p.panicReporter==nil{return}
  defer func(){_ = recover()}()
  p.panicReporter(ctx,value,debug.Stack())
 }
