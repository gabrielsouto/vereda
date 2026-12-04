package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	"github.com/gabrielsouto/vereda/queue"
)

// openJobs abre o backend da fila; os testes trocam por um SQLite em arquivo.
var openJobs = func(ctx context.Context) (queue.Backend, func() error, error) {
	db, err := data.Open(ctx)
	if err != nil {
		return nil, nil, err
	}
	return db.Jobs(), db.DB.Close, nil
}

// journalEntry é o payload do job journal.append: acrescenta "label worker"
// ao arquivo depois da pausa. Até a tentativa Fail, o job falha de propósito.
type journalEntry struct {
	File    string `json:"file"`
	Label   string `json:"label"`
	Fail    int    `json:"fail"`
	PauseMS int    `json:"pause_ms"`
}

func journalAppend(worker string) queue.Handler {
	return queue.Handle(func(ctx context.Context, entry journalEntry, job queue.Job) error {
		if job.Attempts <= entry.Fail {
			return fmt.Errorf("falha simulada na tentativa %d", job.Attempts)
		}
		if entry.File == "" {
			return fmt.Errorf("%w: payload sem file", queue.ErrReject)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(entry.PauseMS) * time.Millisecond):
		}
		file, err := os.OpenFile(entry.File, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(file, entry.Label, worker)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		return err
	})
}

// Comandos de fila, iguais aos Queue*Command da referência. Os prazos são em
// segundos inteiros e a espera entre consultas, em milissegundos.
func registerQueue(app *console.Program) error {
	id := console.Argument{Name: "id", Help: "Identificador do job", Required: true}
	queueName := console.Option{Name: "queue", Help: "Fila", Default: "default"}
	anyQueue := console.Option{Name: "queue", Help: "Fila (vazio para todas)", Default: ""}
	commands := []console.Command{
		{
			Name: "queue push", Summary: "Enfileira um job com payload JSON.",
			Arguments: []console.Argument{{Name: "job", Help: "Nome do job", Required: true}},
			Options: []console.Option{
				{Name: "payload", Help: "Payload em JSON", Default: "{}"}, queueName,
				{Name: "delay", Help: "Atraso antes da disponibilidade (segundos)", Default: "0"},
				{Name: "attempts", Help: "Limite de tentativas", Default: "3"},
			},
			Run: withJobs(push),
		},
		{
			Name: "queue worker", Summary: "Reserva e executa jobs até a fila esvaziar ou até um limite.",
			Options: []console.Option{
				queueName, {Name: "name", Help: "Nome do worker nas reservas e no trabalho"},
				{Name: "max-jobs", Help: "Encerra depois desse número de jobs", Default: "0"},
				{Name: "max-runtime", Help: "Encerra depois desse tempo (segundos)", Default: "0"},
				{Name: "sleep", Help: "Espera entre consultas sem job (milissegundos)", Default: "200"},
				{Name: "retry-delay", Help: "Espera antes de cada nova tentativa (segundos)", Default: "0"},
				{Name: "lease", Help: "Prazo da reserva (segundos)", Default: "60"},
			},
			Run: withJobs(work),
		},
		{
			Name: "queue status", Summary: "Mostra a situação e as tentativas de um job.",
			Arguments: []console.Argument{id},
			Run: withJobs(func(ctx context.Context, jobs queue.Backend, i *console.Invocation) error {
				job, err := getJob(ctx, jobs, i.Argument("id"))
				if err != nil {
					return err
				}
				return say(i, fmt.Sprintf("%s attempts=%d/%d", job.State, job.Attempts, job.MaxAttempts))
			}),
		},
		{
			Name: "queue failed", Summary: "Lista os jobs falhados com o último erro.",
			Options: []console.Option{anyQueue},
			Run: withJobs(func(ctx context.Context, jobs queue.Backend, i *console.Invocation) error {
				failed, err := jobs.Failed(ctx, i.Option("queue"))
				if err != nil {
					return err
				}
				for _, job := range failed {
					say(i, fmt.Sprintf("%d %s attempts=%d/%d %s", job.ID, job.Name, job.Attempts, job.MaxAttempts, job.LastError))
				}
				return nil
			}),
		},
		{
			Name: "queue requeue", Summary: "Devolve um job falhado à fila, com as tentativas zeradas.",
			Arguments: []console.Argument{id},
			Run: withJobs(func(ctx context.Context, jobs queue.Backend, i *console.Invocation) error {
				job, err := getJob(ctx, jobs, i.Argument("id"))
				if err != nil {
					return err
				}
				ok, err := jobs.Requeue(ctx, job.ID, time.Now())
				if err != nil {
					return err
				}
				if !ok {
					return fmt.Errorf("o job %d não está falhado", job.ID)
				}
				return say(i, fmt.Sprintf("requeued %d", job.ID))
			}),
		},
		{
			Name: "queue purge_failed", Summary: "Remove os jobs falhados.",
			Options: []console.Option{anyQueue},
			Run: withJobs(func(ctx context.Context, jobs queue.Backend, i *console.Invocation) error {
				n, err := jobs.PurgeFailed(ctx, i.Option("queue"))
				if err != nil {
					return err
				}
				return say(i, fmt.Sprintf("purged %d", n))
			}),
		},
	}
	for _, c := range commands {
		if err := app.Register(c); err != nil {
			return err
		}
	}
	return nil
}

func withJobs(run func(context.Context, queue.Backend, *console.Invocation) error) func(context.Context, *console.Invocation) error {
	return func(ctx context.Context, invocation *console.Invocation) error {
		jobs, closeDB, err := openJobs(ctx)
		if err != nil {
			return err
		}
		defer closeDB()
		return run(ctx, jobs, invocation)
	}
}

func getJob(ctx context.Context, jobs queue.Backend, raw string) (queue.Job, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return queue.Job{}, fmt.Errorf("identificador de job inválido %q", raw)
	}
	job, err := jobs.Get(ctx, id)
	if errors.Is(err, queue.ErrNotFound) {
		return job, fmt.Errorf("o job %d não existe", id)
	}
	return job, err
}

func intOption(i *console.Invocation, name string) (int, error) {
	n, err := strconv.Atoi(i.Option(name))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("--%s espera um inteiro não negativo, recebeu %q", name, i.Option(name))
	}
	return n, nil
}

func push(ctx context.Context, jobs queue.Backend, i *console.Invocation) error {
	var payload json.RawMessage
	if err := json.Unmarshal([]byte(i.Option("payload")), &payload); err != nil {
		return fmt.Errorf("--payload não é JSON válido: %w", err)
	}
	delay, err := secondsOption(i, "delay")
	if err != nil {
		return err
	}
	attempts, err := intOption(i, "attempts")
	if err != nil || attempts == 0 {
		return fmt.Errorf("--attempts espera um inteiro positivo, recebeu %q", i.Option("attempts"))
	}
	id, err := queue.Client{Backend: jobs}.Push(ctx, i.Argument("job"), payload,
		queue.Options{Queue: i.Option("queue"), Delay: delay, MaxAttempts: attempts})
	if err != nil {
		return err
	}
	return say(i, fmt.Sprintf("pushed %d", id))
}

func work(ctx context.Context, jobs queue.Backend, i *console.Invocation) error {
	var seconds [3]time.Duration
	for n, name := range []string{"max-runtime", "retry-delay", "lease"} {
		d, err := secondsOption(i, name)
		if err != nil {
			return err
		}
		seconds[n] = d
	}
	maxJobs, err := intOption(i, "max-jobs")
	if err != nil {
		return err
	}
	sleep, err := intOption(i, "sleep")
	if err != nil {
		return err
	}
	name := i.Option("name")
	if name == "" {
		name = "go-" + strconv.Itoa(os.Getpid())
	}
	worker := &queue.Worker{
		Backend: jobs, Queue: i.Option("queue"), Name: name, RetryDelay: seconds[1], Lease: seconds[2],
		Handlers: map[string]queue.Handler{"journal.append": journalAppend(name)},
	}
	limits := queue.Limits{MaxJobs: maxJobs, MaxRuntime: seconds[0], Sleep: time.Duration(sleep) * time.Millisecond}
	return worker.Run(ctx, limits, func(o queue.Outcome) {
		say(i, fmt.Sprintf("%s %d %s attempt=%d", o.Result, o.Job.ID, o.Job.Name, o.Job.Attempts))
	})
}
