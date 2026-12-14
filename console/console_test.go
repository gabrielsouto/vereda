package console

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestExecucaoComSubcomandoEntradaESaida(t *testing.T) {
	p := New("demo")
	list := Command{
		Name: "catalog list", Summary: "Lista artigos",
		Arguments: []Argument{{Name: "author", Required: true, Choices: []string{"lia", "rui"}}},
		Options: []Option{
			{Name: "format", Default: "text", Choices: []string{"json", "text"}},
			{Name: "verbose", Boolean: true},
		},
		Run: func(_ context.Context, i *Invocation) error {
			_, err := fmt.Fprintf(i.Out(), "%s %s %t\n", i.Argument("author"), i.Option("format"), i.Bool("verbose"))
			return err
		},
	}
	preview := Command{Name: "catalog preview", Run: func(ctx context.Context, i *Invocation) error {
		answer, err := i.Ask("Autor: ")
		if err != nil {
			return err
		}
		return i.Call(ctx, "catalog", "list", answer, "--format=json", "--verbose")
	}}
	for _, command := range []Command{list, preview} {
		if err := p.Register(command); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		args   []string
		input  string
		output string
		code   int
	}{
		{[]string{"catalog", "list", "--verbose=false", "lia"}, "", "lia text false\n", ExitOK},
		{[]string{"catalog", "list", "--verbose", "--", "lia"}, "", "lia text true\n", ExitOK},
		{[]string{"catalog", "list", "--", "--verbose"}, "", "", ExitUsage},
		{[]string{"catalog", "preview"}, "rui", "Autor: rui json true\n", ExitOK},
		{[]string{"catalog", "preview"}, "", "Autor: ", ExitError},
		{[]string{"catalog", "preview"}, "outro\n", "Autor: ", ExitUsage},
		{[]string{"catalog", "list"}, "", "", ExitUsage},
		{[]string{"catalog", "list", "lia", "--format"}, "", "", ExitUsage},
		{[]string{"catalog", "list", "lia", "--format", "--verbose"}, "", "", ExitUsage},
		{[]string{"catalog", "list", "lia", "--verbose=sim"}, "", "", ExitUsage},
		{[]string{"catalog", "list", "lia", "rui"}, "", "", ExitUsage},
		{[]string{"catalog", "other"}, "", "", ExitUsage},
	} {
		code, out, stderr := memory(t.Context(), p, tc.args, tc.input)
		if code != tc.code || out != tc.output || (tc.code != ExitOK) != (stderr != "") {
			t.Errorf("%v: código %d, stdout %q, stderr %q", tc.args, code, out, stderr)
		}
	}
}

func TestAjudaCompletionERegistro(t *testing.T) {
	p := New("demo")
	command := Command{Name: "catalog list", Summary: "Lista artigos",
		Arguments: []Argument{{Name: "author", Required: true, Choices: []string{"rui", "lia"}}},
		Options:   []Option{{Name: "format", Default: "text", Choices: []string{"text", "json"}}},
		Run:       func(context.Context, *Invocation) error { return nil },
	}
	if err := p.Register(command); err != nil {
		t.Fatal(err)
	}
	command.Options[0].Choices[1] = "xml"
	for _, invalid := range []Command{
		command,
		{Name: "catalog", Run: command.Run},
		{Name: "catalog list further", Run: command.Run},
		{Name: "help custom", Run: command.Run},
		{Name: "invalid", Options: []Option{{Name: "help"}}, Run: command.Run},
	} {
		if err := p.Register(invalid); err == nil {
			t.Errorf("registrou comando inválido %q", invalid.Name)
		}
	}
	if code, out, _ := memory(t.Context(), p, []string{"catalog", "list", "--help"}, ""); code != 0 ||
		!strings.Contains(out, "Uso: demo catalog list <author>") || !strings.Contains(out, "--format") {
		t.Fatalf("ajuda: %d %q", code, out)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"completion", "cat"}, "catalog\n"},
		{[]string{"completion", "commands"}, "catalog completion help\n"},
		{[]string{"completion", "subcommands", "catalog"}, "list\n"},
		{[]string{"completion", "options", "catalog", "list"}, "--format --help -h\n"},
		{[]string{"completion", "options", "catalog", "ausente"}, "\n"},
		{[]string{"completion", "commands", "-q"}, ""},
		{[]string{"completion", "catalog", "l"}, "list\n"},
		{[]string{"completion", "catalog", "list", "l"}, "lia\n"},
		{[]string{"completion", "catalog", "list", "lia", "--f"}, "--format\n"},
		{[]string{"completion", "catalog", "list", "--format=j"}, "--format=json\n"},
		{[]string{"completion", "catalog", "list", "--format", "j"}, "json\n"},
	} {
		if code, out, _ := memory(t.Context(), p, tc.args, ""); code != 0 || out != tc.want {
			t.Errorf("%v: %d %q", tc.args, code, out)
		}
	}
}

func TestFalhasDeAcaoEContexto(t *testing.T) {
	p := New("demo")
	if code := p.ExecuteCLI(t.Context(), []string{"completion"}, Streams{}); code != 1 {
		t.Fatalf("completion sem modo: código %d", code)
	}
	failure := errors.New("falha de exemplo")
	if err := p.Register(Command{Name: "check", Run: func(context.Context, *Invocation) error { return failure }}); err != nil {
		t.Fatal(err)
	}
	if code, _, output := memory(t.Context(), p, []string{"check"}, ""); code != ExitError || !strings.Contains(output, failure.Error()) {
		t.Fatalf("falha de comando: %d %q", code, output)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if code, _, output := memory(ctx, p, []string{"check"}, ""); code != ExitError || !strings.Contains(output, context.Canceled.Error()) {
		t.Fatalf("contexto cancelado: %d %q", code, output)
	}
}

func memory(ctx context.Context, p *Program, args []string, stdin string) (int, string, string) {
	var out, err bytes.Buffer
	status := p.Execute(ctx, args, Streams{In: strings.NewReader(stdin), Out: &out, Err: &err})
	return status, out.String(), err.String()
}
