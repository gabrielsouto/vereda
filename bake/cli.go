package bake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
)

// CLI liga o gerador a um programa de console. O framework não conhece os
// drivers da aplicação: Introspect, quando definido, abre o banco e lê o
// esquema para o "bake all". Sem ele, o comando "bake all" não é registrado.
type CLI struct {
	Introspect func(ctx context.Context, invocation *console.Invocation, table string) (Table, error)
	// Tables lista as tabelas do banco para "bake all all", "bake model all"
	// e para a lista que os comandos mostram sem argumento, como o
	// TableScanner do Cake. Sem ela, só tabelas nomeadas são aceitas.
	Tables func(ctx context.Context, invocation *console.Invocation) ([]string, error)
	// AllOptions são opções extras dos comandos de tabela, lidas por
	// Introspect e Tables (por exemplo --connection).
	AllOptions []console.Option
	// Snapshot lê o esquema da conexão escolhida sem modificar o banco.
	Snapshot func(context.Context, *console.Invocation, []string) (migrate.Dialect, []schema.Table, error)
	// Ungrouped registra "project", "command" e "all" sem o grupo "bake",
	// para um executável dedicado ao gerador.
	Ungrouped bool
}

var (
	dirOption    = console.Option{Name: "dir", Help: "Raiz do projeto (onde está o go.mod)", Default: "."}
	forceOption  = console.Option{Name: "force", Help: "Sobrescreve arquivos existentes", Boolean: true}
	themeOption = console.Option{Name:"theme",Help:"Seleciona tema configurado em vereda-bake.json"}
	updateOption = console.Option{Name: "update", Help: "Regrava só os arquivos que não foram editados", Boolean: true}
)

// Register acrescenta "bake project", "bake command" e, com Introspect,
// "bake all", "bake model", "bake controller", "bake template" e
// "bake fixture" ao programa.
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
			Options:   []console.Option{dirOption, forceOption, updateOption, themeOption},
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
	commands = append(commands, extensionCommands()...)
	commands = append(commands, cli.migrationCommands()...)
	if cli.Introspect != nil {
		commands = append(commands, cli.tableCommands()...)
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
	if theme:=invocation.Option("theme");theme!=""{if cfg.Themes[theme]==""{return cfg,fmt.Errorf("bake: tema desconhecido %q",theme)};cfg.Theme=theme}
	if cfg.Theme!=""{
		info,err:=os.Stat(filepath.Join(root,filepath.FromSlash(cfg.Themes[cfg.Theme])))
		if err!=nil||!info.IsDir(){return cfg,fmt.Errorf("bake: diretório de tema indisponível %q",cfg.Theme)}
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

// tableCommands são os comandos que leem o esquema de uma tabela. Como no
// Cake, sem argumento eles listam as tabelas, e "all" gera todas.
func (cli CLI) tableCommands() []console.Command {
	kinds := []struct {
		name, summary string
		parts         []Part
		options       []console.Option
	}{
		{"all", "Gera model, controller, templates, fixture e teste de uma tabela.", Parts,
			[]console.Option{{Name: "everything", Help: "Gera todas as tabelas, como o \"all\" no lugar do nome", Boolean: true}, countOption}},
		{"model", "Gera a entidade e a Table de uma tabela.", []Part{Model}, nil},
		{"controller", "Gera o controller e as rotas de uma tabela.", []Part{Controller}, nil},
		{"template", "Gera os templates index, view, add e edit de uma tabela.", []Part{Template}, nil},
		{"fixture", "Gera a fixture de testes de uma tabela.", []Part{Fixture}, []console.Option{countOption}},
		{"test", "Gera o teste HTTP do CRUD de uma tabela.", []Part{Test}, nil},
	}
	commands := make([]console.Command, 0, len(kinds))
	for _, kind := range kinds {
		options := append([]console.Option{dirOption, forceOption, updateOption, themeOption}, kind.options...)
		options = append(options, cli.AllOptions...)
		commands = append(commands, console.Command{
			Name: "bake " + kind.name, Summary: kind.summary,
			Arguments: []console.Argument{{Name: "table", Help: `Tabela do banco; "all" gera todas e, sem nome, as tabelas são listadas`}},
			Options:   options,
			Run: func(ctx context.Context, invocation *console.Invocation) error {
				return cli.bakeTables(ctx, invocation, kind.name, kind.parts)
			},
		})
	}
	return commands
}

var countOption = console.Option{Name: "count", Help: "Número de registros da fixture", Default: "1"}

func (cli CLI) bakeTables(ctx context.Context, invocation *console.Invocation, kind string, parts []Part) error {
	root := invocation.Option("dir")
	cfg, err := projectConfig(invocation, root)
	if err != nil {
		return err
	}
	if cfg.Module == "" {
		return fmt.Errorf("bake: go.mod não encontrado em %s", root)
	}
	count := 1
	if raw := invocation.Option("count"); raw != "" {
		if count, err = strconv.Atoi(raw); err != nil || count < 1 {
			return fmt.Errorf("bake: --count deve ser um inteiro positivo, não %q", raw)
		}
	}
	table := invocation.Argument("table")
	everything := table == "all" || kind == "all" && invocation.Bool("everything")
	if table == "" && !everything {
		if cli.Tables == nil {
			return errors.New("bake: informe a tabela")
		}
		names, err := cli.Tables(ctx, invocation)
		if err != nil {
			return err
		}
		out := invocation.Out()
		fmt.Fprintln(out, "Escolha uma tabela para gerar:")
		for _, name := range names {
			fmt.Fprintf(out, "- %s\n", name)
		}
		return nil
	}
	names := []string{table}
	if everything {
		if cli.Tables == nil {
			return errors.New("bake: este programa não lista tabelas; informe o nome")
		}
		if names, err = cli.Tables(ctx, invocation); err != nil {
			return err
		}
	}
	templates := cfg.TemplatesFor(root)
	for _, name := range names {
		schema, err := cli.Introspect(ctx, invocation, name)
		if err != nil {
			return err
		}
		if everything && !hasID(schema.Columns) {
			// Tabelas de junção sem id são geradas pelas associações das pontas.
			fmt.Fprintf(invocation.Out(), "ignorada    %s (sem chave primária id)\n", name)
			continue
		}
		files, err := templates.Bake(cfg.Module, schema, Options{Command: "bake " + kind + " " + name, Records: count}, parts...)
		if err != nil {
			return err
		}
		if err := write(invocation, root, cfg, files); err != nil {
			return err
		}
	}
	return nil
}
