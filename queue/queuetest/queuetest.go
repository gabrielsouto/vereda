// Package queuetest confere backends de queue, como o Memory do framework e
// o SQL da aplicação.
package queuetest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/queue"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type note struct {
	Label string `json:"label"`
	Fail  int    `json:"fail"`
}

func setup(backend queue.Backend) (*clock, queue.Client, *queue.Worker, *[]string) {
	c := &clock{now: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
	var mu sync.Mutex
	var done []string
	worker := &queue.Worker{
		Backend: backend, Name: "w1", RetryDelay: 30 * time.Second, Now: c.Now,
		Handlers: map[string]queue.Handler{
			"note": queue.Handle(func(_ context.Context, n note, job queue.Job) error {
				if job.Attempts <= n.Fail {
					return fmt.Errorf("falha simulada na tentativa %d", job.Attempts)
				}
				mu.Lock()
				done = append(done, n.Label)
				mu.Unlock()
				return nil
			}),
			"reject": func(context.Context, queue.Job) error { return fmt.Errorf("%w: dado inválido", queue.ErrReject) },
			"panic":  func(context.Context, queue.Job) error { panic("quebrou") },
		},
	}
	return c, queue.Client{Backend: backend, Now: c.Now}, worker, &done
}

func expect(t *testing.T, backend queue.Backend, id int64, state queue.State, attempts int) queue.Job {
	t.Helper()
	job, err := backend.Get(context.Background(), id)
	if err != nil || job.State != state || job.Attempts != attempts {
		t.Fatalf("job %d: %s com %d tentativa(s) (%v), esperava %s com %d", id, job.State, job.Attempts, err, state, attempts)
	}
	return job
}

func once(t *testing.T, w *queue.Worker) *queue.Outcome {
	t.Helper()
	outcome, err := w.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return outcome
}

// Contract confere as regras que todo Backend segue: disponibilidade no
// horário, novas tentativas com atraso, falhas esgotadas, recusa, panic,
// requeue, purge e reservas vencidas. newBackend devolve um backend vazio.
func Contract(t *testing.T, newBackend func() queue.Backend) {
	t.Helper()
	backend := newBackend()
	ctx := context.Background()
	c, client, worker, done := setup(backend)

	// Atraso: o job só fica disponível no horário previsto.
	delayed, err := client.Push(ctx, "note", note{Label: "atrasado"}, queue.Options{Delay: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if outcome := once(t, worker); outcome != nil {
		t.Fatalf("o job atrasado não deveria estar disponível: %+v", outcome)
	}
	c.Add(time.Minute)
	if outcome := once(t, worker); outcome == nil || outcome.Result != queue.Acked || outcome.Job.ID != delayed {
		t.Fatalf("esperava confirmar o job atrasado: %+v", outcome)
	}
	expect(t, backend, delayed, queue.Done, 1)

	// Nova tentativa depois do atraso de retry, e sucesso na segunda.
	retried, _ := client.Push(ctx, "note", note{Label: "segunda", Fail: 1}, queue.Options{MaxAttempts: 3})
	if outcome := once(t, worker); outcome.Result != queue.Retried {
		t.Fatalf("esperava retry: %+v", outcome)
	}
	job := expect(t, backend, retried, queue.Pending, 1)
	if job.LastError != "falha simulada na tentativa 1" {
		t.Fatalf("último erro %q", job.LastError)
	}
	if outcome := once(t, worker); outcome != nil {
		t.Fatal("o retry deveria respeitar o atraso")
	}
	c.Add(30 * time.Second)
	if outcome := once(t, worker); outcome.Result != queue.Acked {
		t.Fatalf("esperava sucesso na segunda tentativa: %+v", outcome)
	}
	expect(t, backend, retried, queue.Done, 2)

	// Tentativas esgotadas, recusa, handler ausente e panic viram falhas.
	exhausted, _ := client.Push(ctx, "note", note{Label: "nunca", Fail: 9}, queue.Options{MaxAttempts: 2})
	once(t, worker)
	c.Add(30 * time.Second)
	if outcome := once(t, worker); outcome.Result != queue.Failure {
		t.Fatalf("esperava falha esgotada: %+v", outcome)
	}
	expect(t, backend, exhausted, queue.Failed, 2)
	rejected, _ := client.Push(ctx, "reject", nil, queue.Options{MaxAttempts: 5})
	unknown, _ := client.Push(ctx, "sem-handler", nil, queue.Options{})
	panicked, _ := client.Push(ctx, "panic", nil, queue.Options{MaxAttempts: 1})
	for range 3 {
		if outcome := once(t, worker); outcome.Result != queue.Failure {
			t.Fatalf("esperava falha: %+v", outcome)
		}
	}
	expect(t, backend, rejected, queue.Failed, 1)
	expect(t, backend, unknown, queue.Failed, 1)
	if job := expect(t, backend, panicked, queue.Failed, 1); job.LastError != "panic: quebrou" {
		t.Fatalf("erro do panic %q", job.LastError)
	}
	failed, err := backend.Failed(ctx, "default")
	if err != nil || len(failed) != 4 {
		t.Fatalf("falhas %d (%v)", len(failed), err)
	}

	// Requeue devolve à fila com tentativas zeradas; purge remove o resto.
	if ok, err := backend.Requeue(ctx, exhausted, c.Now()); !ok || err != nil {
		t.Fatalf("requeue: %v %v", ok, err)
	}
	if ok, _ := backend.Requeue(ctx, delayed, c.Now()); ok {
		t.Fatal("job concluído não volta à fila")
	}
	expect(t, backend, exhausted, queue.Pending, 0)
	if n, err := backend.PurgeFailed(ctx, "default"); n != 3 || err != nil {
		t.Fatalf("purge: %d %v", n, err)
	}
	if _, err := backend.Get(ctx, rejected); !errors.Is(err, queue.ErrNotFound) {
		t.Fatalf("job removido: %v", err)
	}

	// Reserva vencida: outro worker retoma e o token antigo perde a posse.
	other := *worker
	other.Name = "w2"
	stale, _ := client.Push(ctx, "note", note{Label: "retomado"}, queue.Options{Queue: "lenta", MaxAttempts: 2})
	first, err := backend.Reserve(ctx, "lenta", "w1:antigo", c.Now(), time.Minute)
	if err != nil || first == nil || first.ID != stale {
		t.Fatalf("reserva: %+v %v", first, err)
	}
	if again, _ := backend.Reserve(ctx, "lenta", "w2:novo", c.Now(), time.Minute); again != nil {
		t.Fatal("job reservado não pode ser reservado de novo")
	}
	c.Add(time.Minute)
	other.Queue = "lenta"
	if outcome := once(t, &other); outcome.Result != queue.Acked || outcome.Job.Attempts != 2 {
		t.Fatalf("w2 deveria retomar: %+v", outcome)
	}
	if ok, _ := backend.Ack(ctx, stale, "w1:antigo", c.Now()); ok {
		t.Fatal("o token vencido não confirma")
	}
	exhaustedLease, _ := client.Push(ctx, "note", note{}, queue.Options{Queue: "lenta", MaxAttempts: 1})
	backend.Reserve(ctx, "lenta", "w1:perdido", c.Now(), time.Second)
	c.Add(time.Second)
	if outcome := once(t, &other); outcome != nil {
		t.Fatalf("reserva vencida sem tentativas deveria falhar, não rodar: %+v", outcome)
	}
	expect(t, backend, exhaustedLease, queue.Failed, 1)

	// Um worker que perde a reserva durante a execução não grava o desfecho.
	stolen, _ := client.Push(ctx, "steal", nil, queue.Options{Queue: "lenta"})
	other.Handlers = map[string]queue.Handler{"steal": func(ctx context.Context, job queue.Job) error {
		c.Add(time.Minute)
		if taken, err := backend.Reserve(ctx, "lenta", "intruso", c.Now(), time.Minute); err != nil || taken == nil || taken.ID != job.ID {
			t.Errorf("o intruso deveria retomar o job: %+v %v", taken, err)
		}
		return nil
	}}
	if outcome := once(t, &other); outcome.Result != queue.Lost {
		t.Fatalf("esperava reserva perdida: %+v", outcome)
	}
	if job := expect(t, backend, stolen, queue.Reserved, 2); job.Token != "intruso" {
		t.Fatalf("token %q", job.Token)
	}

	if got := fmt.Sprint(*done); got != "[atrasado segunda retomado]" {
		t.Fatalf("trabalhos %s", got)
	}
	if _, err := client.Push(ctx, "", nil, queue.Options{}); err == nil {
		t.Fatal("nome vazio deveria falhar")
	}
}

// Concurrent enfileira jobs e roda workers em goroutines até a fila
// esvaziar; cada job deve rodar uma única vez.
func Concurrent(t *testing.T, backend queue.Backend, workers, jobs int) {
	t.Helper()
	client := queue.Client{Backend: backend}
	ctx := context.Background()
	for i := range jobs {
		if _, err := client.Push(ctx, "count", i, queue.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	var seen sync.Map
	var duplicates, total atomic.Int64
	handler := queue.Handle(func(_ context.Context, n int, _ queue.Job) error {
		if _, loaded := seen.LoadOrStore(n, true); loaded {
			duplicates.Add(1)
		}
		total.Add(1)
		return nil
	})
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			w := &queue.Worker{Backend: backend, Name: fmt.Sprint("w", i), Handlers: map[string]queue.Handler{"count": handler}}
			if err := w.Run(ctx, queue.Limits{}, nil); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if total.Load() != int64(jobs) || duplicates.Load() != 0 {
		t.Fatalf("%d execuções de %d jobs, %d repetidas", total.Load(), jobs, duplicates.Load())
	}
}
