// Package seed executa os seeds de uma aplicação, como o "bin/cake seeds" do
// plugin Migrations do CakePHP: cada seed roda uma vez, numa transação, e fica
// registrado em vereda_seeds (o cake_seeds do Cake) com o plugin e o horário.
//
// Em Go um seed é um valor, não uma classe:
//
//	seed.Seed{
//		Name:         "ArticlesSeed",
//		Dependencies: []string{"UsersSeed"},
//		Run: func(ctx context.Context, db seed.Executor) error {
//			_, err := db.ExecContext(ctx, "INSERT INTO articles (title) VALUES ('Olá')")
//			return err
//		},
//	}
package seed

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/migrate"
)

// Executor é a transação recebida pelo seed. Em dry-run, ExecContext apenas
// registra o comando; as leituras continuam indo ao banco.
type Executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Seed declara dados iniciais. Name segue o nome da classe no Cake, como
// "ArticlesSeed"; na linha de comando o sufixo Seed é opcional.
type Seed struct {
	Name         string
	Dependencies []string
	// Idempotent roda o seed a cada execução e atualiza o horário registrado,
	// como isIdempotent() retornando true.
	Idempotent bool
	// ShouldExecute, quando definido, pode pular o seed (shouldExecute()).
	ShouldExecute func(context.Context, Executor) (bool, error)
	Run           func(context.Context, Executor) error
}

// Runner executa os seeds de uma conexão. Plugin separa o registro dos seeds
// de um plugin, como a coluna plugin de cake_seeds.
type Runner struct {
	DB      *sql.DB
	Dialect migrate.Dialect
	Seeds   []Seed
	Plugin  string
}

// Table é a tabela que registra os seeds executados.
const Table = "vereda_seeds"

// Options seleciona os seeds de "seeds run". Names vazio executa todos.
type Options struct {
	Names  []string
	Force  bool // executa de novo seeds já registrados (--force)
	Fake   bool // só registra, sem executar (--fake)
	DryRun bool // registra os comandos em Result.Statements sem gravar (--dry-run)
}

// Result descreve o que aconteceu com cada seed, na ordem de execução.
type Result struct {
	Name       string
	Status     string // seeded, faked, skipped ou already
	Elapsed    time.Duration
	Statements []string
}

// State é uma linha de "seeds status".
type State struct {
	Name       string
	Plugin     string
	Executed   bool
	ExecutedAt time.Time
	Idempotent bool
}

// Run executa os seeds pedidos e as dependências ainda não executadas.
func (r Runner) Run(ctx context.Context, options Options) ([]Result, error) {
	ordered, err := r.ordered()
	if err != nil {
		return nil, err
	}
	selected := ordered
	if len(options.Names) > 0 {
		selected = nil
		for _, name := range options.Names {
			s, ok := r.find(name)
			if !ok {
				return nil, fmt.Errorf("seed: o seed %q não existe", name)
			}
			selected = append(selected, s)
		}
	}
	if err := r.ensureTable(ctx); err != nil {
		return nil, err
	}
	executed, err := r.executed(ctx)
	if err != nil {
		return nil, err
	}
	var results []Result
	visited := map[string]bool{}
	var execute func(Seed) error
	execute = func(s Seed) error {
		if visited[s.Name] {
			return nil
		}
		visited[s.Name] = true
		result, err := r.execute(ctx, s, options, executed, func() error {
			for _, dependency := range s.Dependencies {
				d, _ := r.find(dependency)
				if !executed[d.Name] {
					if err := execute(d); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if result.Status != "" {
			results = append(results, result)
		}
		return err
	}
	for _, s := range selected {
		if err := execute(s); err != nil {
			return results, err
		}
	}
	return results, nil
}

func (r Runner) execute(ctx context.Context, s Seed, options Options, executed map[string]bool, dependencies func() error) (Result, error) {
	result := Result{Name: s.Name}
	if s.ShouldExecute != nil {
		ok, err := s.ShouldExecute(ctx, r.DB)
		if err != nil {
			return result, fmt.Errorf("seed %s: %w", s.Name, err)
		}
		if !ok {
			result.Status = "skipped"
			return result, nil
		}
	}
	if !options.Force && !s.Idempotent && executed[s.Name] {
		result.Status = "already"
		return result, nil
	}
	// As dependências pendentes rodam antes, cada uma na própria transação.
	if !options.Fake {
		if err := dependencies(); err != nil {
			return result, err
		}
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if options.Fake {
		if err := r.record(ctx, tx, s.Name); err != nil {
			return result, err
		}
		result.Status = "faked"
		executed[s.Name] = true
		return result, tx.Commit()
	}
	start := time.Now()
	var db Executor = tx
	recorder := &dryRun{Tx: tx}
	if options.DryRun {
		db = recorder
	}
	if err := s.Run(ctx, db); err != nil {
		return result, fmt.Errorf("seed %s: %w", s.Name, err)
	}
	result.Elapsed = time.Since(start)
	result.Status = "seeded"
	if options.DryRun {
		result.Statements = recorder.statements
		return result, nil
	}
	if err := r.record(ctx, tx, s.Name); err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	executed[s.Name] = true
	return result, nil
}

// Status lista os seeds na ordem de execução e se cada um já rodou.
func (r Runner) Status(ctx context.Context) ([]State, error) {
	ordered, err := r.ordered()
	if err != nil {
		return nil, err
	}
	log, err := r.log(ctx)
	if err != nil {
		return nil, err
	}
	states := make([]State, 0, len(ordered))
	for _, s := range ordered {
		at, ok := log[s.Name]
		states = append(states, State{Name: s.Name, Plugin: r.Plugin, Executed: ok, ExecutedAt: at, Idempotent: s.Idempotent})
	}
	return states, nil
}

// Reset esquece a execução dos seeds informados (todos, se nenhum), para que
// rodem de novo. Os dados inseridos permanecem, como em "seeds reset".
func (r Runner) Reset(ctx context.Context, names []string, dryRun bool) ([]string, error) {
	var selected []string
	if len(names) == 0 {
		for _, s := range r.Seeds {
			selected = append(selected, s.Name)
		}
	} else {
		for _, name := range names {
			s, ok := r.find(name)
			if !ok {
				return nil, fmt.Errorf("seed: o seed %q não existe", name)
			}
			selected = append(selected, s.Name)
		}
	}
	if dryRun {
		return selected, nil
	}
	if err := r.ensureTable(ctx); err != nil {
		return nil, err
	}
	for _, name := range selected {
		query, args := r.bind("DELETE FROM "+Table+" WHERE seed_name = ? AND "+r.pluginWhere(), name)
		if _, err := r.DB.ExecContext(ctx, query, args...); err != nil {
			return nil, err
		}
	}
	return selected, nil
}

// find aceita o nome completo ou sem o sufixo Seed, como normalizeSeedName.
func (r Runner) find(name string) (Seed, bool) {
	for _, s := range r.Seeds {
		if s.Name == name || s.Name == name+"Seed" {
			return s, true
		}
	}
	return Seed{}, false
}

// ordered põe as dependências antes de cada seed e recusa ciclos.
func (r Runner) ordered() ([]Seed, error) {
	names := map[string]bool{}
	for _, s := range r.Seeds {
		if s.Name == "" || s.Run == nil || names[s.Name] {
			return nil, fmt.Errorf("seed: declaração inválida ou repetida %q", s.Name)
		}
		names[s.Name] = true
	}
	var out []Seed
	visited := map[string]bool{}
	var visit func(Seed, []string) error
	visit = func(s Seed, path []string) error {
		if visited[s.Name] {
			return nil
		}
		if slices.Contains(path, s.Name) {
			return fmt.Errorf("seed: dependência circular: %s", strings.Join(append(path, s.Name), " -> "))
		}
		for _, dependency := range s.Dependencies {
			d, ok := r.find(dependency)
			if !ok {
				return fmt.Errorf("seed: %s depende de %q, que não existe", s.Name, dependency)
			}
			if err := visit(d, append(path, s.Name)); err != nil {
				return err
			}
		}
		visited[s.Name] = true
		out = append(out, s)
		return nil
	}
	for _, s := range r.Seeds {
		if err := visit(s, nil); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r Runner) ensureTable(ctx context.Context) error {
	if r.DB == nil {
		return errors.New("seed: conexão ausente")
	}
	timestamp := map[migrate.Dialect]string{migrate.SQLServer: "DATETIME2", migrate.MySQL: "DATETIME",
		migrate.PostgreSQL: "TIMESTAMP", migrate.SQLite: "TIMESTAMP"}[r.Dialect]
	if timestamp == "" {
		return fmt.Errorf("seed: dialeto desconhecido %q", r.Dialect)
	}
	ddl := Table + " (plugin VARCHAR(100) NULL, seed_name VARCHAR(100) NOT NULL, executed_at " + timestamp + " NULL)"
	statement := "CREATE TABLE IF NOT EXISTS " + ddl
	if r.Dialect == migrate.SQLServer {
		statement = "IF OBJECT_ID('" + Table + "', 'U') IS NULL CREATE TABLE " + ddl
	}
	_, err := r.DB.ExecContext(ctx, statement)
	return err
}

func (r Runner) record(ctx context.Context, tx *sql.Tx, name string) error {
	query, args := r.bind("DELETE FROM "+Table+" WHERE seed_name = ? AND "+r.pluginWhere(), name)
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	var plugin any
	if r.Plugin != "" {
		plugin = r.Plugin
	}
	query, args = r.bind("INSERT INTO "+Table+" (plugin, seed_name, executed_at) VALUES (?, ?, ?)",
		plugin, name, time.Now().UTC().Truncate(time.Second))
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func (r Runner) executed(ctx context.Context) (map[string]bool, error) {
	log, err := r.log(ctx)
	if err != nil {
		return nil, err
	}
	executed := make(map[string]bool, len(log))
	for name := range log {
		executed[name] = true
	}
	return executed, nil
}

func (r Runner) log(ctx context.Context) (map[string]time.Time, error) {
	if err := r.ensureTable(ctx); err != nil {
		return nil, err
	}
	query, args := r.bind("SELECT seed_name, executed_at FROM " + Table + " WHERE " + r.pluginWhere())
	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	log := map[string]time.Time{}
	for rows.Next() {
		var name string
		var at sql.NullTime
		if err := rows.Scan(&name, &at); err != nil {
			return nil, err
		}
		log[name] = at.Time
	}
	return log, rows.Err()
}

func (r Runner) pluginWhere() string {
	if r.Plugin == "" {
		return "plugin IS NULL"
	}
	return "plugin = '" + strings.ReplaceAll(r.Plugin, "'", "''") + "'"
}

// bind troca os "?" pelo marcador do dialeto.
func (r Runner) bind(query string, args ...any) (string, []any) {
	if r.Dialect != migrate.SQLServer && r.Dialect != migrate.PostgreSQL {
		return query, args
	}
	var out strings.Builder
	n := 0
	for _, c := range query {
		if c != '?' {
			out.WriteRune(c)
			continue
		}
		n++
		if r.Dialect == migrate.SQLServer {
			out.WriteString("@p" + strconv.Itoa(n))
		} else {
			out.WriteString("$" + strconv.Itoa(n))
		}
	}
	return out.String(), args
}

// dryRun guarda as escritas e deixa as leituras irem ao banco.
type dryRun struct {
	*sql.Tx
	statements []string
}

func (d *dryRun) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	statement := query
	if len(args) > 0 {
		statement += fmt.Sprintf(" %v", args)
	}
	d.statements = append(d.statements, statement)
	return driverResult{}, nil
}

type driverResult struct{}

func (driverResult) LastInsertId() (int64, error) { return 0, nil }
func (driverResult) RowsAffected() (int64, error) { return 0, nil }
