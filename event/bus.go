// Package event fornece registro e despacho síncrono de eventos tipados.
package event

import (
	"context"
	"slices"
	"sort"
	"sync"
)

// Event é a notificação entregue aos listeners de um nome.
type Event[T any] struct {
	Name    string
	Data    T
	stopped bool
}

// Stop impede que os listeners seguintes recebam o evento atual.
func (e *Event[T]) Stop() { e.stopped = true }

type Listener[T any] func(context.Context, *Event[T]) error

type entry[T any] struct {
	id       uint64
	priority int
	handle   Listener[T]
}

// Bus registra listeners por nome. O valor zero está pronto para uso e o
// registro é seguro para uso concorrente. Mantenha o Bus por referência.
type Bus[T any] struct {
	mu     sync.RWMutex
	nextID uint64
	byName map[string][]entry[T]
}

// On registra um listener e devolve a função que remove esse registro.
// Números menores executam primeiro. Empates preservam a ordem de registro.
func (b *Bus[T]) On(name string, priority int, handle Listener[T]) func() {
	if handle == nil {
		panic("event: listener nulo")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.byName == nil {
		b.byName = make(map[string][]entry[T])
	}
	b.nextID++
	id := b.nextID
	listeners := b.byName[name]
	pos := sort.Search(len(listeners), func(i int) bool { return listeners[i].priority > priority })
	b.byName[name] = slices.Insert(listeners, pos, entry[T]{id: id, priority: priority, handle: handle})
	return func() { b.remove(name, id) }
}

func (b *Bus[T]) remove(name string, id uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	listeners := b.byName[name]
	idx := slices.IndexFunc(listeners, func(item entry[T]) bool { return item.id == id })
	if idx < 0 {
		return
	}
	if len(listeners) == 1 {
		delete(b.byName, name)
		return
	}
	b.byName[name] = slices.Delete(listeners, idx, idx+1)
}

// Dispatch entrega o evento aos listeners registrados no início do despacho.
// Um erro ou Stop interrompe a entrega. O booleano informa se Stop foi chamado.
func (b *Bus[T]) Dispatch(ctx context.Context, name string, data T) (stopped bool, err error) {
	b.mu.RLock()
	listeners := slices.Clone(b.byName[name])
	b.mu.RUnlock()
	e := Event[T]{Name: name, Data: data}
	for _, listener := range listeners {
		if err := listener.handle(ctx, &e); err != nil || e.stopped {
			return e.stopped, err
		}
	}
	return false, nil
}
