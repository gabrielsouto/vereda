package testsuite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/gabrielsouto/vereda/event"
)

// Recorder guarda os valores em ordem, inclusive quando o produtor é concorrente.
type Recorder[T any] struct {
	mu     sync.Mutex
	values []T
}

func (r *Recorder[T]) record(value T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.values = append(r.values, value)
}

func (r *Recorder[T]) Values() []T {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.values)
}

func (r *Recorder[T]) Assert(t testing.TB, want ...T) {
	t.Helper()
	got := r.Values()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("valores registrados %+v, esperava %+v", got, want)
	}
}

// Watch registra os eventos até o final do teste. Project deve retornar
// um valor independente caso os dados originais possam mudar.
func Watch[T, V any](t testing.TB, bus *event.Bus[T], name string, project func(T) V) *Recorder[V] {
	t.Helper()
	result := &Recorder[V]{}
	remove := bus.On(name, 0, func(_ context.Context, e *event.Event[T]) error {
		result.record(project(e.Data))
		return nil
	})
	t.Cleanup(remove)
	return result
}

// Mailbox implementa o envio para uma caixa de teste em memória. Use um valor
// de mensagem imutável ou passe uma cópia ao enviar.
type Mailbox[T any] struct{ Recorder[T] }

func (m *Mailbox[T]) Send(ctx context.Context, message T) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.record(message)
	return nil
}

// Logs cria loggers slog que escrevem registros JSON no mesmo buffer seguro.
type Logs struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (l *Logs) Logger(options *slog.HandlerOptions) *slog.Logger {
	return slog.New(slog.NewJSONHandler(l, options))
}

func (l *Logs) Write(content []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buffer.Write(content)
}

// Entries retorna os registros estruturados do logger, com seus atributos.
func (l *Logs) Entries() ([]map[string]any, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	decoder := json.NewDecoder(bytes.NewReader(l.buffer.Bytes()))
	var entries []map[string]any
	for {
		var entry map[string]any
		err := decoder.Decode(&entry)
		if errors.Is(err, io.EOF) {
			return entries, nil
		}
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
}
