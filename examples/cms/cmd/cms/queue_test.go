package main

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/migrate"
	"github.com/gabrielsouto/vereda/queue"
	_ "modernc.org/sqlite"
)

func TestComandosDaFila(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "jobs.sqlite"))+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	backend := queue.SQL{DB: db, Dialect: migrate.SQLite}
	if err := backend.CreateTable(t.Context()); err != nil {
		t.Fatal(err)
	}
	previous := openJobs
	openJobs = func(context.Context) (queue.Backend, func() error, error) {
		return backend, func() error { return nil }, nil
	}
	t.Cleanup(func() { openJobs = previous })
	program, err := newProgram()
	if err != nil {
		t.Fatal(err)
	}
	run := func(want int, args ...string) []string {
		t.Helper()
		var out, errs bytes.Buffer
		code := program.Execute(t.Context(), args, console.Streams{In: strings.NewReader(""), Out: &out, Err: &errs})
		if code != want {
			t.Fatalf("%v: código %d, saída %q, erro %q", args, code, out.String(), errs.String())
		}
		return strings.Fields(strings.ReplaceAll(out.String(), "\n", " | "))
	}
	journal := filepath.ToSlash(filepath.Join(dir, "journal.txt"))
	payload := func(label string, fail int) string {
		return `{"file":"` + journal + `","label":"` + label + `","fail":` + string(rune('0'+fail)) + `}`
	}
	line := func(args ...string) string { return strings.Join(run(console.ExitOK, args...), " ") }

	if got := line("queue", "push", "journal.append", "--payload", payload("atrasado", 0), "--delay", "60"); got != "pushed 1 |" {
		t.Fatalf("push: %q", got)
	}
	if got := line("queue", "worker", "--name", "w1"); got != "" {
		t.Fatalf("o job atrasado não deveria rodar: %q", got)
	}
	if got := line("queue", "status", "1"); got != "pending attempts=0/3 |" {
		t.Fatalf("status: %q", got)
	}
	line("queue", "push", "journal.append", "--payload", payload("segunda", 1))
	line("queue", "push", "journal.append", "--payload", payload("nunca", 5), "--attempts", "2")
	got := line("queue", "worker", "--name", "w1")
	if got != "retry 2 journal.append attempt=1 | retry 3 journal.append attempt=1 | acked 2 journal.append attempt=2 | failed 3 journal.append attempt=2 |" {
		t.Fatalf("worker: %q", got)
	}
	if got := line("queue", "status", "3"); got != "failed attempts=2/2 |" {
		t.Fatalf("status falhado: %q", got)
	}
	if got := line("queue", "failed"); got != "3 journal.append attempts=2/2 falha simulada na tentativa 2 |" {
		t.Fatalf("failed: %q", got)
	}
	run(console.ExitError, "queue", "requeue", "2")
	run(console.ExitError, "queue", "status", "99")
	run(console.ExitError, "queue", "push", "journal.append", "--payload", "{")
	if got := line("queue", "requeue", "3"); got != "requeued 3 |" {
		t.Fatalf("requeue: %q", got)
	}
	if got := line("queue", "status", "3"); got != "pending attempts=0/2 |" {
		t.Fatalf("status depois do requeue: %q", got)
	}
	line("queue", "push", "inexistente")
	if got := line("queue", "worker", "--name", "w1"); got != "retry 3 journal.append attempt=1 | failed 4 inexistente attempt=1 | failed 3 journal.append attempt=2 |" {
		t.Fatalf("job sem handler: %q", got)
	}
	if got := line("queue", "purge_failed"); got != "purged 2 |" {
		t.Fatalf("purge: %q", got)
	}
	content, err := os.ReadFile(journal)
	if err != nil || string(content) != "segunda w1\n" {
		t.Fatalf("diário %q (%v)", content, err)
	}
}
