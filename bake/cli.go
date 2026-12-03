package bake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gabrielsouto/vereda/console"
)

// CLI liga o gerador a um programa de console. O framework não conhece os
// drivers da aplicação: Introspect, quando definido, abre o banco e lê o
// esquema para o "bake all". Sem ele, o comando "bake all" não é registrado.
type CLI struct {
	Introspect func(ctx context.Context, invocation *console.Invocation, table string) (Table, error)
	// AllOptions são opções extras do "bake all", lidas por Introspect.
	AllOptions []console.Option
	// Ungrouped registra "project", "command" e "all" sem o grupo "bake",
	// para um executável dedicado ao gerador.
	Ungrouped bool
}

var (
	dirOption    = console.Option{Name: "dir", Help: "Raiz do projeto (onde está o go.mod)", Default: "."}
	forceOption  = console.Option{Name: "force", Help: "Sobrescreve arquivos existentes", Boolean: true}
	updateOption = console.Option{Name: "update", Help: "Regrava só os arquivos que não foram editados", Boolean: true}
)

// Register acrescenta "bake project", "bake command" e, com Introspect,
// "bake all" ao programa.
func Register(program *console.Program, cli CLI) error {
	commands := []console.Command{
		{
			Name: "bake project", Summary: "Cria uma aplicação Vereda em uma pasta vazia.",
			Arguments: []console.Argument{{Name: "dir", Help: "Pasta do projeto", Required: true}},
			Options: []console.Option{
				{Name: "module", Help: "Caminho do módulo Go, como example.com/minhaapp"},
				{Name: "name", Help: "Nome do executável de console (padrão: fim do módulo)"},
				{Name: "replace", Help: "Clone local do Vereda para a diretiva replace"},
			},
			Run: runProject,
		},
		{
			Name: "bake command", Summary: "Gera um comando de console e seu teste.",
			Arguments: []console.Argument{{Name: "name", Help: `Nome do comando; use aspas para subcomandos, como "report daily"`, Required: true}},
			Options:   []console.Option{dirOption, forceOption, updateOption},
			Run: func(ctx context.Context, invocation *console.Invocation) error {
				root := invocation.Option("dir")
				cfg, err := projectConfig(invocation, root)
				if err != nil {
					return err
				}
				files, err := cfg.TemplatesFor(root).Command(cfg.Commands, invocation.Argument("name"))
				if err != nil {
					return err
				}
				return write(invocation, root, cfg, files)
			},
		},
	}
	if cli.Introspect != nil {
		options := append([]console.Option{dirOption, forceOption, updateOption}, cli.AllOptions...)
		commands = append(commands, console.Command{
			Name: "bake all", Summary: "Gera entidade, Table, controller, rotas, templates e teste de uma tabela.",
			Arguments: []console.Argument{{Name: "table", Help: "Tabela do banco", Required: true}},
			Options:   options,
			Run: func(ctx context.Context, invocation *console.Invocation) error {
				root := invocation.Option("dir")
				cfg, err := projectConfig(invocation, root)
				if err != nil {
					return err
				}
				if cfg.Module == "" {
					return fmt.Errorf("bake: go.mod não encontrado em %s", root)
				}
				schema, err := cli.Introspect(ctx, invocation, invocation.Argument("table"))
				if err != nil {
					return err
				}
				files, err := cfg.TemplatesFor(root).Generate(cfg.Module, schema)
				if err != nil {
					return err
				}
				return write(invocation, root, cfg, files)
			},
		})
	}
	for _, command := range commands {
		if cli.Ungrouped {
			command.Name = strings.TrimPrefix(command.Name, "bake ")
		}
		if err := program.Register(command); err != nil {
			return err
		}
	}
	return nil
}

func runProject(ctx context.Context, invocation *console.Invocation) error {
	root := invocation.Argument("dir")
	module := invocation.Option("module")
	if module == "" {
		return errors.New("bake: informe --module, como --module example.com/minhaapp")
	}
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("bake: a pasta %s não está vazia", root)
	}
	replace := invocation.Option("replace")
	if replace != "" {
		if replace, err = filepath.Abs(replace); err != nil {
			return err
		}
	}
	files, err := Templates{}.Project(ProjectOptions{Module: module, Name: invocation.Option("name"), Replace: replace})
	if err != nil {
		return err
	}
	if err := report(invocation.Out(), root, Writer{Root: root})(files); err != nil {
		return err
	}
	_, err = fmt.Fprintf(invocation.Out(), "Próximos passos: cd %s && go mod tidy && go test ./...\n", root)
	return err
}

func projectConfig(invocation *console.Invocation, root string) (ProjectConfig, error) {
	cfg, err := LoadConfig(root)
	if err != nil {
		return cfg, fmt.Errorf("bake: %s: %w", ConfigFile, err)
	}
	switch force, update := invocation.Bool("force"), invocation.Bool("update"); {
	case force && update:
		return cfg, errors.New("bake: use --force ou --update, não os dois")
	case force:
		cfg.Existing = Force
	case update:
		cfg.Existing = Update
	}
	return cfg, nil
}

func write(invocation *console.Invocation, root string, cfg ProjectConfig, files []File) error {
	return report(invocation.Out(), root, Writer{Root: root, Existing: cfg.Existing})(files)
}

func report(out io.Writer, root string, writer Writer) func([]File) error {
	return func(files []File) error {
		results, err := writer.Write(files)
		for _, r := range results {
			hint := ""
			switch r.Action {
			case "mantido":
				hint = " (use --update ou --force para regravar)"
			case "editado":
				hint = " (editado depois da geração; use --force para sobrescrever)"
			}
			if _, werr := fmt.Fprintf(out, "%-11s %s%s\n", r.Action, r.Path, hint); werr != nil {
				return werr
			}
		}
		return err
	}
}
