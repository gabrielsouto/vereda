package migrations_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/seed"
)

func insert(query string) func(context.Context, seed.Executor) error {
	return func(ctx context.Context, db seed.Executor) error {
		_, err := db.ExecContext(ctx, query)
		return err
	}
}

func count(t *testing.T, r seed.Runner, table string) int {
	t.Helper()
	var n int
	if err := r.DB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func seedRunner(t *testing.T) seed.Runner {
	db := openResetDB(t)
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE users (id INTEGER PRIMARY KEY); CREATE TABLE articles (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id))"); err != nil {
		t.Fatal(err)
	}
	return seed.Runner{DB: db, Dialect: migrate.SQLite, Seeds: []seed.Seed{
		{Name: "ArticlesSeed", Dependencies: []string{"UsersSeed"}, Run: insert("INSERT INTO articles (user_id) VALUES (1)")},
		{Name: "UsersSeed", Run: insert("INSERT INTO users (id) VALUES (1)")},
		{Name: "CountersSeed", Idempotent: true, Run: insert("SELECT 1")},
	}}
}

// Como "seeds run": dependências primeiro, cada seed uma vez, idempotentes sempre.
func TestSeedsRodamUmaVezNaOrdemDasDependencias(t *testing.T) {
	ctx := t.Context()
	r := seedRunner(t)
	results, err := r.Run(ctx, seed.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, result := range results {
		order = append(order, result.Name+":"+result.Status)
	}
	if !slices.Equal(order, []string{"UsersSeed:seeded", "ArticlesSeed:seeded", "CountersSeed:seeded"}) {
		t.Fatalf("ordem: %v", order)
	}
	results, err = r.Run(ctx, seed.Options{})
	if err != nil || count(t, r, "users") != 1 || count(t, r, "articles") != 1 {
		t.Fatalf("segunda rodada repetiu dados: %v", err)
	}
	if results[len(results)-1].Status != "seeded" || results[0].Status != "already" {
		t.Fatalf("segunda rodada: %+v", results)
	}
	// --force repete; o nome curto, sem Seed, também é aceito.
	if _, err := r.Run(ctx, seed.Options{Names: []string{"Articles"}, Force: true}); err != nil || count(t, r, "articles") != 2 {
		t.Fatalf("force: %v", err)
	}
	if _, err := r.Run(ctx, seed.Options{Names: []string{"Nope"}}); err == nil {
		t.Fatal("seed inexistente aceito")
	}
}

func TestSeedsStatusResetFakeEDryRun(t *testing.T) {
	ctx := t.Context()
	r := seedRunner(t)
	// Executar um seed isolado roda antes a dependência pendente.
	if _, err := r.Run(ctx, seed.Options{Names: []string{"ArticlesSeed"}}); err != nil {
		t.Fatal(err)
	}
	states, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	executed := map[string]bool{}
	for _, s := range states {
		executed[s.Name] = s.Executed
	}
	if !executed["UsersSeed"] || !executed["ArticlesSeed"] || executed["CountersSeed"] || states[0].Name != "UsersSeed" {
		t.Fatalf("status: %+v", states)
	}
	reset, err := r.Reset(ctx, []string{"Articles"}, true)
	if err != nil || !slices.Equal(reset, []string{"ArticlesSeed"}) {
		t.Fatalf("reset dry-run: %v %v", reset, err)
	}
	if _, err := r.Reset(ctx, []string{"Articles"}, false); err != nil {
		t.Fatal(err)
	}
	// Dry-run lista o INSERT sem gravar.
	results, err := r.Run(ctx, seed.Options{Names: []string{"ArticlesSeed"}, DryRun: true})
	if err != nil || len(results) != 1 || !strings.HasPrefix(results[0].Statements[0], "INSERT INTO articles") || count(t, r, "articles") != 1 {
		t.Fatalf("dry-run: %+v %v", results, err)
	}
	// Fake registra sem inserir.
	if _, err := r.Run(ctx, seed.Options{Names: []string{"ArticlesSeed"}, Fake: true}); err != nil || count(t, r, "articles") != 1 {
		t.Fatalf("fake: %v", err)
	}
	states, _ = r.Status(ctx)
	if !states[1].Executed {
		t.Fatalf("fake não registrou: %+v", states)
	}
}

func TestSeedComFalhaNaoRegistraEDesfaz(t *testing.T) {
	ctx := t.Context()
	r := seedRunner(t)
	r.Seeds = append(r.Seeds, seed.Seed{Name: "BrokenSeed", Run: func(ctx context.Context, db seed.Executor) error {
		if _, err := db.ExecContext(ctx, "INSERT INTO users (id) VALUES (9)"); err != nil {
			return err
		}
		return errors.New("falha proposital")
	}})
	if _, err := r.Run(ctx, seed.Options{Names: []string{"BrokenSeed"}}); err == nil {
		t.Fatal("falha não propagada")
	}
	if count(t, r, "users") != 0 {
		t.Fatal("a transação do seed com falha não foi desfeita")
	}
	states, _ := r.Status(ctx)
	for _, s := range states {
		if s.Name == "BrokenSeed" && s.Executed {
			t.Fatal("seed com falha registrado")
		}
	}
	r.Seeds = append(r.Seeds, seed.Seed{Name: "LoopSeed", Dependencies: []string{"LoopSeed"}, Run: insert("SELECT 1")})
	if _, err := r.Run(ctx, seed.Options{}); err == nil || !strings.Contains(err.Error(), "circular") {
		t.Fatalf("ciclo: %v", err)
	}
}
