package main

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/lock"
	"github.com/gabrielsouto/vereda/migrate"
)

func openLockDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestLockSQLTitularEExpiracao(t *testing.T) {
	ctx := t.Context()
	db := openLockDB(t, filepath.Join(t.TempDir(), "locks.sqlite"))
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	engine := lock.SQL{DB: db, Dialect: migrate.SQLite, Now: func() time.Time { return now }}
	if err := engine.CreateTable(ctx); err != nil {
		t.Fatal(err)
	}
	if err := engine.CreateTable(ctx); err != nil {
		t.Fatal("CreateTable deveria ser idempotente:", err)
	}
	locks := &lock.Locker{Engine: engine, Prefix: "cms_"}
	first, err := locks.Acquire(ctx, "relatório", time.Minute)
	if err != nil || first == nil {
		t.Fatalf("aquisição: %v", err)
	}
	if other, err := locks.Acquire(ctx, "relatório", time.Minute); other != nil || err != nil {
		t.Fatalf("o recurso deveria estar ocupado: %v", err)
	}
	if ok, _ := locks.Claim("relatório", strings.Repeat("f", 32)).Release(ctx); ok {
		t.Fatal("token alheio liberou o lock")
	}
	now = now.Add(time.Minute)
	if ok, _ := first.Refresh(ctx, 0); ok {
		t.Fatal("o titular vencido não pode renovar")
	}
	next, err := locks.Acquire(ctx, "relatório", time.Minute)
	if err != nil || next == nil {
		t.Fatalf("a expiração deveria liberar o recurso: %v", err)
	}
	if ok, _ := first.Release(ctx); ok {
		t.Fatal("o titular anterior liberou a nova aquisição")
	}
	if held, _ := locks.IsLocked(ctx, "relatório"); !held {
		t.Fatal("a nova aquisição deveria continuar valendo")
	}
	if ok, err := next.Release(ctx); !ok || err != nil {
		t.Fatalf("o titular deveria liberar: %v", err)
	}
	var rows int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM vereda_locks").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("a tabela deveria ficar vazia: %d (%v)", rows, err)
	}
}

// Quatro processos disputam o mesmo lock numa base SQLite em arquivo: só um
// adquire e grava o trabalho protegido.
func TestLockSQLEntreProcessos(t *testing.T) {
	if testing.Short() {
		t.Skip("inicia processos filhos")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "locks.sqlite")
	if err := (lock.SQL{DB: openLockDB(t, path), Dialect: migrate.SQLite}).CreateTable(t.Context()); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "work.txt")
	outputs := make([]string, 4)
	var wg sync.WaitGroup
	for n := range outputs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(os.Args[0], "-test.run=^TestLockProcessoFilho$")
			cmd.Env = append(os.Environ(), "VEREDA_LOCK_DB="+path, "VEREDA_LOCK_WORK="+work, fmt.Sprintf("VEREDA_LOCK_LABEL=p%d", n))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("processo %d: %v\n%s", n, err, out)
			}
			outputs[n] = strings.SplitN(string(out), "\n", 2)[0]
		}()
	}
	wg.Wait()
	acquired := 0
	for _, out := range outputs {
		if out == "acquired" {
			acquired++
		} else if out != "busy" {
			t.Fatalf("saída inesperada %q", out)
		}
	}
	lines, _ := os.ReadFile(work)
	if acquired != 1 || len(strings.Fields(string(lines))) != 1 {
		t.Fatalf("esperava um titular e uma gravação: %v, trabalho %q", outputs, lines)
	}
}

func TestLockProcessoFilho(t *testing.T) {
	path := os.Getenv("VEREDA_LOCK_DB")
	if path == "" {
		t.Skip("executado só como processo filho")
	}
	locks := &lock.Locker{Engine: lock.SQL{DB: openLockDB(t, path), Dialect: migrate.SQLite}}
	acquired, err := locks.Acquire(t.Context(), "relatório", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if acquired == nil {
		fmt.Println("busy")
		return
	}
	fmt.Println("acquired")
	file, err := os.OpenFile(os.Getenv("VEREDA_LOCK_WORK"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(file, os.Getenv("VEREDA_LOCK_LABEL"))
	file.Close()
	// Segura o lock até os outros processos tentarem.
	time.Sleep(2 * time.Second)
	if ok, err := acquired.Release(t.Context()); !ok || err != nil {
		t.Fatalf("liberação: %v %v", ok, err)
	}
}
