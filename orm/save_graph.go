package orm

import (
	"context"
	"errors"

	"github.com/gabrielsouto/vereda/event"
)

// ErrTransactionRequired indica que o ORM não controla o commit da conexão.
var ErrTransactionRequired = errors.New("orm: a gravação exige uma conexão que abra transações")

// SavePlan descreve a gravação de um registro e das associações que dependem dele.
// As etapas antes do commit sempre recebem a conexão da mesma transação.
type SavePlan[T any] struct {
	Rules        func(context.Context, Queryer, *T) error
	Save         func(context.Context, Queryer, *T) error
	Associations []func(context.Context, Queryer, *T) error
	AfterSave    func(context.Context, Queryer, *T) error
	AfterCommit  func(context.Context, T)
	Events       *event.Bus[WriteEvent[T]]
}

// SaveGraph devolve o registro gravado depois do commit. A cópia de value é
// rasa. Se uma etapa precisar alterar slices ou ponteiros, crie a cópia primeiro.
// Depois de um rollback, nem o registro nem o evento AfterCommit são publicados.
func SaveGraph[T any](ctx context.Context, db Queryer, value T, plan SavePlan[T]) (T, error) {
	if plan.Save == nil {
		var zero T
		return zero, errors.New("orm: falta a etapa de gravação principal")
	}
	err := transact(ctx, db, true, func(tx Queryer) error {
		if plan.Rules != nil {
			if err := plan.dispatch(ctx, BeforeRules, tx, &value); err != nil {
				return err
			}
			if err := plan.Rules(ctx, tx, &value); err != nil {
				return err
			}
			if err := plan.dispatch(ctx, AfterRules, tx, &value); err != nil {
				return err
			}
		}
		if err := plan.dispatch(ctx, BeforeSave, tx, &value); err != nil {
			return err
		}
		if err := plan.Save(ctx, tx, &value); err != nil {
			return err
		}
		for _, save := range plan.Associations {
			if err := save(ctx, tx, &value); err != nil {
				return err
			}
		}
		if plan.AfterSave != nil {
			if err := plan.AfterSave(ctx, tx, &value); err != nil {
				return err
			}
		}
		return plan.dispatch(ctx, AfterSave, tx, &value)
	})
	if err != nil {
		var zero T
		return zero, err
	}
	if plan.AfterCommit != nil {
		plan.AfterCommit(ctx, value)
	}
	committed := value
	if err := plan.dispatch(ctx, AfterCommit, nil, &committed); err != nil {
		return value, &PostCommitError{Cause: err}
	}
	return value, nil
}
