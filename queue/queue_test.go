package queue_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/queue"
	"github.com/gabrielsouto/vereda/queue/queuetest"
)

func TestContratoDoBackendEmMemoria(t *testing.T) {
	queuetest.Contract(t, func() queue.Backend { return &queue.Memory{} })
}

func TestWorkersConcorrentesNaoRepetemJobs(t *testing.T) {
	queuetest.Concurrent(t, &queue.Memory{}, 8, 40)
}

func TestRunRespeitaLimites(t *testing.T) {
	backend := &queue.Memory{}
	client := queue.Client{Backend: backend}
	for i := range 5 {
		client.Push(context.Background(), "ok", i, queue.Options{})
	}
	w := &queue.Worker{Backend: backend, Handlers: map[string]queue.Handler{"ok": func(context.Context, queue.Job) error { return nil }}}
	var results []queue.Result
	if err := w.Run(context.Background(), queue.Limits{MaxJobs: 2}, func(o queue.Outcome) { results = append(results, o.Result) }); err != nil || len(results) != 2 {
		t.Fatalf("max-jobs: %v %v", results, err)
	}
	start := time.Now()
	if err := w.Run(context.Background(), queue.Limits{MaxRuntime: 300 * time.Millisecond, Sleep: 20 * time.Millisecond}, nil); err != nil ||
		time.Since(start) < 300*time.Millisecond {
		t.Fatalf("max-runtime deveria esperar a fila: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := w.Run(ctx, queue.Limits{MaxJobs: 1}, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("contexto: %v", err)
	}
}
