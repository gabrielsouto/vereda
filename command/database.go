package command

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/schema"
	"github.com/gabrielsouto/vereda/seed"
	"github.com/gabrielsouto/vereda/text"
)

// Database liga os comandos "migrations" e "seeds" às conexões e às
// declarações da aplicação e dos plugins. É o equivalente Go de
// config/Migrations, config/Seeds e da opção --connection do Cake.
type Database struct {
	// Open abre a conexão nomeada em --connection ("default" sem a opção).
	Open func(ctx context.Context, connection string) (*sql.DB, migrate.Dialect, error)
	// Migrations devolve as migrations da aplicação (plugin vazio) ou do plugin.
	Migrations func(plugin string, dialect migrate.Dialect) ([]migrate.Migration, error)
	// Seeds devolve os seeds da aplicação (plugin vazio) ou do plugin.
	Seeds func(plugin string) ([]seed.Seed, error)
}

var (
	connectionOption = console.Option{Name: "connection", Short: "c", Default: "default", Help: "Conexão da configuração datasources"}
	pluginOption     = console.Option{Name: "plugin", Short: "p", Help: "Plugin cujas migrations ou seeds serão usados"}
	formatOption     = console.Option{Name: "format", Short: "f", Default: "text", Choices: []string{"text", "json"}, Help: "Formato da saída"}
)

// Migrations registra os comandos do plugin Migrations do CakePHP:
// migrations migrate, rollback, status, mark_migrated, dump e reset.
func Migrations(program *console.Program, db Database) error {
	change := []console.Option{connectionOption, pluginOption,
		{Name: "target", Short: "t", Help: "Versão-alvo"},
		{Name: "count", Short: "k", Help: "Número de migrations"},
		{Name: "dry-run", Short: "x", Boolean: true, Help: "Mostra o SQL sem executá-lo"},
		{Name: "fake", Boolean: true, Help: "Atualiza só o histórico"}}
	return register(program,
		console.Command{Name: "migrations migrate", Summary: "Aplica as migrations pendentes.", Options: change,
			Run: db.runner(func(ctx context.Context, r migrate.Runner, i *console.Invocation) error {
				return changeMigrations(ctx, r, i, false)
			})},
		console.Command{Name: "migrations rollback", Summary: "Reverte migrations aplicadas.", Options: change,
			Run: db.runner(func(ctx context.Context, r migrate.Runner, i *console.Invocation) error {
				return changeMigrations(ctx, r, i, true)
			})},
		console.Command{Name: "migrations status", Summary: "Mostra o estado das migrations.",
			Options: []console.Option{connectionOption, pluginOption, formatOption},
			Run:     db.runner(migrationStatus)},
		console.Command{Name: "migrations mark_migrated", Summary: "Registra migrations como aplicadas sem executá-las.",
			Options: []console.Option{connectionOption, pluginOption,
				{Name: "target", Short: "t", Help: "Versão-alvo"},
				{Name: "only", Short: "o", Boolean: true, Help: "Registra só a versão-alvo"},
				{Name: "exclude", Short: "x", Boolean: true, Help: "Registra até antes da versão-alvo"}},
			Run: db.runner(func(ctx context.Context, r migrate.Runner, i *console.Invocation) error {
				target, err := version(i.Option("target"), false)
				if err != nil {
					return err
				}
				return r.MarkMigrated(ctx, migrate.MarkOptions{Target: target, Only: i.Bool("only"), Exclude: i.Bool("exclude")})
			})},
		console.Command{Name: "migrations dump", Summary: "Grava o esquema atual da conexão em JSON.",
			Options: []console.Option{connectionOption, pluginOption},
			Run: db.runner(func(ctx context.Context, r migrate.Runner, i *console.Invocation) error {
				tables, err := schema.Snapshot(ctx, r.DB, r.Dialect)
				if err != nil {
					return err
				}
				return writeJSON(i.Out(), tables)
			})},
		console.Command{Name: "migrations reset", Summary: "Remove todas as tabelas e reaplica as migrations.",
			Options: []console.Option{connectionOption, pluginOption,
				{Name: "dry-run", Short: "x", Boolean: true, Help: "Lista as tabelas sem alterar a base"},
				{Name: "quiet", Short: "q", Boolean: true, Help: "Não pede confirmação"}},
			Run: db.runner(resetMigrations)},
	)
}

// Seeds registra seeds run, status e reset, como o comando seeds do Cake.
func Seeds(program *console.Program, db Database) error {
	return register(program,
		console.Command{Name: "seeds run", Summary: "Executa os seeds.",
			Arguments: []console.Argument{{Name: "seed", Help: "Seeds separados por vírgula; todos sem o argumento"}},
			Options: []console.Option{connectionOption, pluginOption,
				{Name: "dry-run", Short: "d", Boolean: true, Help: "Mostra os comandos sem gravar"},
				{Name: "fake", Boolean: true, Help: "Registra os seeds sem executá-los"},
				{Name: "force", Short: "f", Boolean: true, Help: "Executa de novo seeds já registrados"},
				{Name: "quiet", Short: "q", Boolean: true, Help: "Não pede confirmação"}},
			Run: db.seeds(runSeeds)},
		console.Command{Name: "seeds status", Summary: "Mostra os seeds executados e pendentes.",
			Options: []console.Option{connectionOption, pluginOption, formatOption},
			Run:     db.seeds(seedStatus)},
		console.Command{Name: "seeds reset", Summary: "Esquece a execução dos seeds para rodá-los de novo.",
			Options: []console.Option{connectionOption, pluginOption,
				{Name: "dry-run", Short: "d", Boolean: true, Help: "Mostra o que seria esquecido"},
				{Name: "seed", Help: "Seeds separados por vírgula; todos sem a opção"}},
			Run: db.seeds(func(ctx context.Context, r seed.Runner, i *console.Invocation) error {
				// Como no Cake: lista, pede confirmação fora do dry-run e só então esquece.
				selected := splitList(i.Option("seed"))
				names, err := r.Reset(ctx, selected, true)
				if err != nil {
					return err
				}
				if len(names) == 0 {
					_, err := fmt.Fprintln(i.Out(), "Nenhum seed para esquecer.")
					return err
				}
				if len(selected) > 0 {
					fmt.Fprintln(i.Out(), "Os seeds a seguir serão esquecidos:")
				} else {
					fmt.Fprintln(i.Out(), "Todos os seeds serão esquecidos:")
				}
				for _, name := range names {
					fmt.Fprintln(i.Out(), "  - "+strings.TrimSuffix(name, "Seed"))
				}
				if i.Bool("dry-run") {
					return nil
				}
				if !confirm(i) {
					_, err := fmt.Fprintln(i.Out(), "Reset cancelado.")
					return err
				}
				if _, err := r.Reset(ctx, selected, false); err != nil {
					return err
				}
				_, err = fmt.Fprintf(i.Out(), "Reset %d seed(s).\n", len(names))
				return err
			})},
	)
}

func (db Database) open(ctx context.Context, i *console.Invocation) (*sql.DB, migrate.Dialect, error) {
	if db.Open == nil {
		return nil, "", errors.New("a aplicação não configurou conexões para o console")
	}
	return db.Open(ctx, i.Option("connection"))
}

func (db Database) runner(run func(context.Context, migrate.Runner, *console.Invocation) error) func(context.Context, *console.Invocation) error {
	return func(ctx context.Context, i *console.Invocation) error {
		conn, dialect, err := db.open(ctx, i)
		if err != nil {
			return err
		}
		defer conn.Close()
		var list []migrate.Migration
		if db.Migrations != nil {
			if list, err = db.Migrations(i.Option("plugin"), dialect); err != nil {
				return err
			}
		}
		return run(ctx, migrate.Runner{DB: conn, Dialect: dialect, Migrations: list, Plugin: i.Option("plugin")}, i)
	}
}

func (db Database) seeds(run func(context.Context, seed.Runner, *console.Invocation) error) func(context.Context, *console.Invocation) error {
	return func(ctx context.Context, i *console.Invocation) error {
		conn, dialect, err := db.open(ctx, i)
		if err != nil {
			return err
		}
		defer conn.Close()
		var list []seed.Seed
		if db.Seeds != nil {
			if list, err = db.Seeds(i.Option("plugin")); err != nil {
				return err
			}
		}
		return run(ctx, seed.Runner{DB: conn, Dialect: dialect, Seeds: list, Plugin: i.Option("plugin")}, i)
	}
}

func version(raw string, allowZero bool) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 || value == 0 && !allowZero {
		return 0, fmt.Errorf("versão-alvo inválida %q", raw)
	}
	return value, nil
}

func changeMigrations(ctx context.Context, r migrate.Runner, i *console.Invocation, reverse bool) error {
	target, err := version(i.Option("target"), reverse)
	if err != nil {
		return err
	}
	options := migrate.ChangeOptions{Reverse: reverse, Target: target, Fake: i.Bool("fake")}
	if raw := i.Option("count"); raw != "" {
		if i.Option("target") != "" {
			return errors.New("informe --target ou --count")
		}
		if options.Count, err = strconv.Atoi(raw); err != nil || options.Count < 1 {
			return fmt.Errorf("quantidade inválida %q", raw)
		}
	} else if reverse && i.Option("target") == "" {
		options.Count = 1
	}
	if i.Bool("dry-run") {
		plan, err := r.Preview(ctx, options)
		if err != nil {
			return err
		}
		for _, statement := range plan {
			fmt.Fprintln(i.Out(), statement)
		}
		return nil
	}
	if err := r.Change(ctx, options); err != nil {
		return err
	}
	_, err = fmt.Fprintln(i.Out(), "All Done.")
	return err
}

// migrationStatus imprime "status id nome", ou o JSON do Cake com status up/down.
func migrationStatus(ctx context.Context, r migrate.Runner, i *console.Invocation) error {
	versions, err := r.Status(ctx)
	if err != nil {
		return err
	}
	type row struct {
		Status string `json:"status"`
		ID     int64  `json:"id"`
		Name   string `json:"name"`
	}
	rows := make([]row, 0, len(versions))
	for _, v := range versions {
		status := "down"
		switch {
		case v.Dirty:
			status = "dirty"
		case v.Applied:
			status = "up"
		}
		rows = append(rows, row{status, v.Number, v.Name})
	}
	if i.Option("format") == "json" {
		return writeJSON(i.Out(), rows)
	}
	for _, r := range rows {
		fmt.Fprintf(i.Out(), "%6s  %d  %s\n", r.Status, r.ID, r.Name)
	}
	return nil
}

func resetMigrations(ctx context.Context, r migrate.Runner, i *console.Invocation) error {
	out := i.Out()
	dryRun := i.Bool("dry-run")
	tables, err := r.Reset(ctx, true)
	if err != nil {
		return err
	}
	if len(tables) == 0 {
		fmt.Fprintln(out, "Nenhuma tabela para remover.")
	} else {
		fmt.Fprintln(out, "As tabelas a seguir serão removidas:")
		for _, table := range tables {
			fmt.Fprintln(out, "  - "+table)
		}
	}
	if dryRun {
		_, err := fmt.Fprintf(out, "DRY-RUN: removeria %d tabela(s) e reaplicaria todas as migrations.\n", len(tables))
		return err
	}
	if len(tables) > 0 && !i.Bool("quiet") {
		answer, err := i.Ask("Todos os dados serão apagados. Deseja continuar? (y/n) [n] ")
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if answer != "y" {
			_, err := fmt.Fprintln(out, "Reset cancelado.")
			return err
		}
	}
	if _, err := r.Reset(ctx, false); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%d tabela(s) removida(s); migrations reaplicadas.\n", len(tables))
	return err
}

// runSeeds segue "seeds run": sem nomes e fora do modo quiet, lista o que vai
// rodar e pede confirmação (y/n, padrão n).
func runSeeds(ctx context.Context, r seed.Runner, i *console.Invocation) error {
	names := splitList(i.Argument("seed"))
	if len(names) == 0 && !i.Bool("quiet") {
		states, err := r.Status(ctx)
		if err != nil {
			return err
		}
		if len(states) == 0 {
			_, err := fmt.Fprintln(i.Out(), "Nenhum seed encontrado.")
			return err
		}
		var willRun []string
		for _, s := range states {
			name := strings.TrimSuffix(s.Name, "Seed")
			switch {
			case s.Idempotent:
				willRun = append(willRun, name+" (idempotent)")
			case i.Bool("force") || !s.Executed:
				willRun = append(willRun, name)
			}
		}
		if len(willRun) == 0 {
			_, err := fmt.Fprintln(i.Out(), "Todos os seeds já foram executados. Use --force para executar de novo.")
			return err
		}
		fmt.Fprintln(i.Out(), "Os seeds a seguir serão executados:")
		for _, name := range willRun {
			fmt.Fprintln(i.Out(), "  - "+name)
		}
		if !confirm(i) {
			_, err := fmt.Fprintln(i.Out(), "Execução de seeds cancelada.")
			return err
		}
	}
	results, err := r.Run(ctx, seed.Options{Names: names, Force: i.Bool("force"),
		Fake: i.Bool("fake"), DryRun: i.Bool("dry-run")})
	for _, result := range results {
		switch result.Status {
		case "seeded":
			fmt.Fprintf(i.Out(), "== %s: seeded %.4fs\n", result.Name, result.Elapsed.Seconds())
		case "already":
			continue
		default:
			fmt.Fprintf(i.Out(), "== %s: %s\n", result.Name, result.Status)
		}
		for _, statement := range result.Statements {
			fmt.Fprintln(i.Out(), statement)
		}
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(i.Out(), "All Done.")
	return err
}

// seedStatus segue o formato de "seeds status": nome sem o sufixo Seed.
func seedStatus(ctx context.Context, r seed.Runner, i *console.Invocation) error {
	states, err := r.Status(ctx)
	if err != nil {
		return err
	}
	type row struct {
		SeedName   string  `json:"seedName"`
		Plugin     *string `json:"plugin"`
		Status     string  `json:"status"`
		ExecutedAt *string `json:"executedAt"`
		Idempotent bool    `json:"idempotent"`
	}
	rows := make([]row, 0, len(states))
	for _, s := range states {
		item := row{SeedName: strings.TrimSuffix(s.Name, "Seed") + " seed", Status: "pending", Idempotent: s.Idempotent}
		if s.Plugin != "" {
			item.Plugin = &s.Plugin
		}
		if s.Executed {
			item.Status = "executed"
			if !s.ExecutedAt.IsZero() {
				at := s.ExecutedAt.UTC().Format(time.DateTime)
				item.ExecutedAt = &at
			}
		}
		rows = append(rows, item)
	}
	if i.Option("format") == "json" {
		return writeJSON(i.Out(), rows)
	}
	for _, r := range rows {
		line := fmt.Sprintf("  %-8s %s", r.Status, r.SeedName)
		if r.ExecutedAt != nil {
			line += " (" + *r.ExecutedAt + ")"
		}
		if r.Idempotent {
			line += " (idempotent)"
		}
		fmt.Fprintln(i.Out(), line)
	}
	return nil
}

// confirm faz a pergunta do askChoice do Cake (y/n, padrão n): só "y" confirma.
func confirm(i *console.Invocation) bool {
	answer, err := i.Ask("Deseja continuar? (y/n) [n] ")
	return (err == nil || errors.Is(err, io.EOF)) && answer == "y"
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, text.Camelize(part))
		}
	}
	return out
}

func writeJSON(w io.Writer, v any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "    ")
	return encoder.Encode(v)
}
