package orm

import (
	"context"
	"fmt"

	"github.com/gabrielsouto/vereda/validation"
)

// Unique verifica uma coluna antes da gravação. Em uma edição, exceptID
// permite manter o valor do próprio registro. A restrição UNIQUE no banco
// continua valendo para gravações concorrentes.
func (t Table[T]) Unique(column string, value any, exceptID *int64, name, message string) validation.Check {
	return validation.Check{
		Field: column, Name: name, Message: message,
		Accept: func(ctx context.Context) (bool, error) {
			taken, err := t.existsExcept(ctx, t.Name, column, value, exceptID)
			return !taken, err
		},
	}
}

// ExistsIn aplica uma regra de referência a uma chave do destino.
func (t Table[T]) ExistsIn(field string, value any, destination, name, message string) validation.Check {
	return validation.Check{
		Field: field, Name: name, Message: message,
		Accept: func(ctx context.Context) (bool, error) {
			if !identifier.MatchString(destination) {
				return false, fmt.Errorf("orm: tabela de destino inválida %q", destination)
			}
			return t.exists(ctx, destination, "id", value)
		},
	}
}
