package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRetryRepeteApenasOperacaoTransitoria(t *testing.T) {
	transient := errors.New("temporário")
	permanent := errors.New("permanente")
	policy := Retry{Attempts: 2, Retryable: func(err error) bool { return errors.Is(err, transient) }}
	tries := 0
	if n, err := policy.Run(t.Context(), func(context.Context) error {
		tries++
		if tries == 1 {
			return transient
		}
		return nil
	}); n != 2 || tries != 2 || err != nil {
		t.Errorf("recuperação = %d chamadas (%d), %v", tries, n, err)
	}
	if n, err := policy.Run(t.Context(), func(context.Context) error { return transient }); n != 2 || !errors.Is(err, transient) {
		t.Errorf("esgotamento = %d, %v", n, err)
	}
	if n, err := policy.Run(t.Context(), func(context.Context) error { return permanent }); n != 1 || !errors.Is(err, permanent) {
		t.Errorf("falha permanente = %d, %v", n, err)
	}
}

func TestRetryCancelaEspera(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	policy := Retry{Attempts: 2, Delay: time.Hour, Retryable: func(error) bool {
		cancel()
		return true
	}}
	if n, err := policy.Run(ctx, func(context.Context) error { return errors.New("temporário") }); n != 1 || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelamento = %d, %v", n, err)
	}
	if n, err := policy.Run(ctx, func(context.Context) error {
		t.Error("chamou a operação com o contexto cancelado")
		return nil
	}); n != 0 || !errors.Is(err, context.Canceled) {
		t.Errorf("contexto expirado = %d, %v", n, err)
	}
}
