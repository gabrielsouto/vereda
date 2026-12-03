package event

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestBusPrioridadeRemocaoEInterrupcao(t *testing.T) {
	var bus Bus[bool]
	var trace []string
	listener := func(label string) Listener[bool] {
		return func(_ context.Context, _ *Event[bool]) error {
			trace = append(trace, label)
			return nil
		}
	}
	bus.On("save", 10, listener("normal A"))
	remove := bus.On("save", 1, listener("removido"))
	bus.On("save", 10, listener("normal B"))
	bus.On("save", 3, func(_ context.Context, e *Event[bool]) error {
		trace = append(trace, "prioritário")
		if e.Data {
			e.Stop()
		}
		return nil
	})
	remove()
	remove()
	if stopped, err := bus.Dispatch(t.Context(), "save", true); err != nil || !stopped || !slices.Equal(trace, []string{"prioritário"}) {
		t.Fatalf("despacho interrompido: %v, %v, %v", trace, stopped, err)
	}
	trace = nil
	if stopped, err := bus.Dispatch(t.Context(), "save", false); err != nil || stopped || !slices.Equal(trace, []string{"prioritário", "normal A", "normal B"}) {
		t.Fatalf("despacho completo: %v, %v, %v", trace, stopped, err)
	}
	boom := errors.New("listener falhou")
	bus.On("save", 0, func(context.Context, *Event[bool]) error { return boom })
	trace = nil
	if _, err := bus.Dispatch(t.Context(), "save", false); !errors.Is(err, boom) || len(trace) != 0 {
		t.Fatalf("despacho com erro: %v, %v", trace, err)
	}
}
