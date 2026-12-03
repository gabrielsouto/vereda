package app

import (
	"context"
	"errors"
	"time"
)

// Retry declara quantas tentativas de uma operação de inicialização são
// permitidas (incluindo a primeira) e quais erros admitem outra tentativa.
// Sem política de erros, a operação roda uma vez.
type Retry struct {
	Attempts  int
	Delay     time.Duration
	Retryable func(error) bool
}

// Run executa apenas a operação fornecida. O contexto limita a operação
// inteira, incluindo a espera. O retorno informa quantas vezes ela foi chamada.
func (r Retry) Run(ctx context.Context, operation func(context.Context) error) (int, error) {
	if r.Attempts < 0 || r.Delay < 0 || operation == nil {
		return 0, errors.New("app: configuração de retry inválida")
	}
	limit := max(1, r.Attempts)
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return attempt - 1, err
		}
		err := operation(ctx)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return attempt, ctxErr
		}
		if err == nil || attempt == limit || r.Retryable == nil || !r.Retryable(err) {
			return attempt, err
		}
		timer := time.NewTimer(r.Delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return attempt, ctx.Err()
		case <-timer.C:
		}
	}
}
