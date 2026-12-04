// Package queue registra e executa jobs em segundo plano, como o plugin
// cakephp/queue: Push enfileira um job com atraso e limite de tentativas, e
// o Worker reserva, executa e confirma, tenta de novo depois de uma falha e
// guarda como falhado o job que esgotou as tentativas. Os backends são
// Memory, para testes, e SQL, numa tabela da base da aplicação.
package queue

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// State é a situação de um job.
type State string

const (
	Pending  State = "pending"
	Reserved State = "reserved"
	Done     State = "done"
	Failed   State = "failed"
)

// Job é um trabalho enfileirado.
type Job struct {
	ID          int64
	Queue       string
	Name        string
	Payload     []byte
	State       State
	Attempts    int
	MaxAttempts int
	AvailableAt time.Time
	// Token identifica a reserva atual; só ela confirma ou devolve o job.
	Token     string
	LastError string
}

// ErrNotFound indica um job inexistente.
var ErrNotFound = errors.New("queue: job não encontrado")

// Backend guarda os jobs. Reserve escolhe um job disponível da fila e o
// marca com o token, de modo que dois workers nunca recebam o mesmo job;
// uma reserva vencida volta a ficar disponível. Ack, Retry e Fail só valem
// para o token da reserva.
type Backend interface {
	Push(ctx context.Context, job Job) (int64, error)
	Reserve(ctx context.Context, queue, token string, now time.Time, lease time.Duration) (*Job, error)
	Ack(ctx context.Context, id int64, token string, now time.Time) (bool, error)
	Retry(ctx context.Context, id int64, token string, availableAt time.Time, reason string) (bool, error)
	Fail(ctx context.Context, id int64, token string, now time.Time, reason string) (bool, error)
	Get(ctx context.Context, id int64) (Job, error)
	Failed(ctx context.Context, queue string) ([]Job, error)
	// Requeue devolve um job falhado à fila, com as tentativas zeradas.
	Requeue(ctx context.Context, id int64, now time.Time) (bool, error)
	PurgeFailed(ctx context.Context, queue string) (int64, error)
}

// Options ajusta um envio, como as opções de QueueManager::push().
type Options struct {
	// Queue é a fila; o padrão é "default".
	Queue string
	// Delay adia a disponibilidade do job.
	Delay time.Duration
	// MaxAttempts limita as execuções; o padrão é 3.
	MaxAttempts int
}

// Client enfileira jobs.
type Client struct {
	Backend Backend
	Now     func() time.Time
}

func now(clock func() time.Time) time.Time {
	if clock != nil {
		return clock()
	}
	return time.Now()
}

// Push enfileira o job com o payload em JSON e devolve o identificador.
func (c Client) Push(ctx context.Context, name string, payload any, options Options) (int64, error) {
	if strings.TrimSpace(name) == "" || len(name) > 190 {
		return 0, fmt.Errorf("queue: nome de job inválido %q", name)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("queue: payload de %s: %w", name, err)
	}
	if options.Queue == "" {
		options.Queue = "default"
	}
	if options.MaxAttempts <= 0 {
		options.MaxAttempts = 3
	}
	if options.Delay < 0 {
		return 0, errors.New("queue: atraso negativo")
	}
	return c.Backend.Push(ctx, Job{
		Queue: options.Queue, Name: name, Payload: data, State: Pending,
		MaxAttempts: options.MaxAttempts, AvailableAt: now(c.Now).Add(options.Delay),
	})
}

// Handler executa um job. Um erro faz o worker tentar de novo, até o
// limite; um erro que envolve ErrReject falha o job na hora, como
// Processor::REJECT.
type Handler func(ctx context.Context, job Job) error

// ErrReject recusa o job sem novas tentativas.
var ErrReject = errors.New("queue: job recusado")

// Handle adapta uma função de payload tipado.
func Handle[T any](fn func(ctx context.Context, payload T, job Job) error) Handler {
	return func(ctx context.Context, job Job) error {
		var payload T
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			return fmt.Errorf("%w: payload inválido: %v", ErrReject, err)
		}
		return fn(ctx, payload, job)
	}
}

// Result é o desfecho de uma execução.
type Result string

const (
	Acked   Result = "acked"
	Retried Result = "retry"
	Failure Result = "failed"
	// Lost indica que a reserva venceu durante a execução e outro worker
	// retomou o job: o desfecho deste worker não foi gravado.
	Lost Result = "lost"
)

// Outcome descreve uma execução do worker.
type Outcome struct {
	Job    Job
	Result Result
	Err    error
}

// Worker reserva e executa jobs de uma fila, como "bin/cake queue worker".
type Worker struct {
	Backend  Backend
	Handlers map[string]Handler
	Queue    string
	// Name entra no token das reservas, para identificar o worker.
	Name string
	// Lease é o prazo da reserva; depois dele, outro worker pode retomar o
	// job. O padrão é um minuto.
	Lease time.Duration
	// RetryDelay é a espera antes de cada nova tentativa.
	RetryDelay time.Duration
	Logger     *slog.Logger
	Now        func() time.Time
}

// RunOnce executa no máximo um job. Sem job disponível, devolve nil.
func (w *Worker) RunOnce(ctx context.Context) (*Outcome, error) {
	queue := w.Queue
	if queue == "" {
		queue = "default"
	}
	lease := w.Lease
	if lease <= 0 {
		lease = time.Minute
	}
	token := w.Name + ":" + strings.ToLower(rand.Text())[:16]
	job, err := w.Backend.Reserve(ctx, queue, token, now(w.Now), lease)
	if err != nil || job == nil {
		return nil, err
	}
	handler := w.Handlers[job.Name]
	if handler == nil {
		err = fmt.Errorf("%w: job %q sem handler", ErrReject, job.Name)
	} else {
		err = run(ctx, handler, *job)
	}
	outcome := &Outcome{Job: *job, Err: err}
	var kept bool
	switch {
	case err == nil:
		outcome.Result = Acked
		kept, err = w.Backend.Ack(ctx, job.ID, token, now(w.Now))
	case errors.Is(err, ErrReject) || job.Attempts >= job.MaxAttempts:
		outcome.Result = Failure
		kept, err = w.Backend.Fail(ctx, job.ID, token, now(w.Now), err.Error())
	default:
		outcome.Result = Retried
		kept, err = w.Backend.Retry(ctx, job.ID, token, now(w.Now).Add(w.RetryDelay), err.Error())
	}
	if err == nil && !kept {
		outcome.Result = Lost
	}
	if w.Logger != nil {
		level := slog.LevelInfo
		if outcome.Result != Acked {
			level = slog.LevelWarn
		}
		attrs := []any{"channel", "queue", "id", job.ID, "job", job.Name, "attempt", job.Attempts, "result", string(outcome.Result)}
		if outcome.Err != nil {
			attrs = append(attrs, "error", outcome.Err.Error())
		}
		w.Logger.Log(ctx, level, "job executado", attrs...)
	}
	return outcome, err
}

func run(ctx context.Context, handler Handler, job Job) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return handler(ctx, job)
}

// Limits encerra o Run, como --max-jobs e --max-runtime no Cake. Com os
// dois zerados, o worker para quando a fila não tem job disponível.
type Limits struct {
	MaxJobs    int
	MaxRuntime time.Duration
	// Sleep é a espera entre consultas sem job; o padrão é 200ms.
	Sleep time.Duration
}

// Run executa jobs até um limite ou até o contexto acabar. report recebe
// cada desfecho.
func (w *Worker) Run(ctx context.Context, limits Limits, report func(Outcome)) error {
	sleep := limits.Sleep
	if sleep <= 0 {
		sleep = 200 * time.Millisecond
	}
	start := time.Now()
	done := 0
	for limits.MaxJobs == 0 || done < limits.MaxJobs {
		if limits.MaxRuntime > 0 && time.Since(start) >= limits.MaxRuntime {
			return nil
		}
		outcome, err := w.RunOnce(ctx)
		if err != nil {
			return err
		}
		if outcome == nil {
			if limits.MaxJobs == 0 && limits.MaxRuntime == 0 {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(sleep):
			}
			continue
		}
		done++
		if report != nil {
			report(*outcome)
		}
	}
	return nil
}
