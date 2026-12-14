package orm

import (
	"context"
	"errors"
	"fmt"

	"github.com/gabrielsouto/vereda/event"
)

const (
	BeforeFind  = "Model.beforeFind"
	BeforeRules = "Model.beforeRules"
	AfterRules  = "Model.afterRules"
	BeforeSave  = "Model.beforeSave"
	AfterSave   = "Model.afterSave"
	AfterCommit = "Model.afterSaveCommit"
)

// ErrEventStopped indica que um listener interrompeu a operação antes do commit.
var ErrEventStopped = errors.New("orm: operação interrompida por um listener")

// TableEvents agrupa os eventos tipados de consulta e gravação de uma Table.
type TableEvents[T any] struct {
	Queries event.Bus[*Query[T]]
	Writes  event.Bus[WriteEvent[T]]
}

// WriteEvent expõe a entidade em gravação e a conexão da transação. Após o
// commit, Tx é nil e Record aponta para uma cópia rasa do resultado.
type WriteEvent[T any] struct {
	Record *T
	Tx     Queryer
}

// PostCommitError indica falha em um listener depois de confirmar a gravação.
// O resultado de SaveGraph permanece disponível.
type PostCommitError struct{ Cause error }

func (e *PostCommitError) Error() string { return fmt.Sprintf("orm: erro após commit: %v", e.Cause) }
func (e *PostCommitError) Unwrap() error { return e.Cause }

func (q Query[T]) beforeFind(ctx context.Context) (Query[T], error) {
	if q.table.Events == nil {
		return q, q.validateQuotedQuery()
	}
	stopped, err := q.table.Events.Queries.Dispatch(ctx, BeforeFind, &q)
	if err == nil && stopped {
		err = ErrEventStopped
	}
	if err==nil {err=q.validateQuotedQuery()}
	return q, err
}

// SaveGraph executa o plano na conexão da Table. Se a Table declara Events,
// o despacho usa o registro da Table em vez do registro fornecido no plano.
func (t Table[T]) SaveGraph(ctx context.Context, value T, plan SavePlan[T]) (T, error) {
	if t.Events != nil {
		plan.Events = &t.Events.Writes
	}
	return SaveGraph(ctx, t.DB, value, plan)
}

func (p SavePlan[T]) dispatch(ctx context.Context, name string, db Queryer, value *T) error {
	if p.Events == nil {
		return nil
	}
	stopped, err := p.Events.Dispatch(ctx, name, WriteEvent[T]{Record: value, Tx: db})
	if err == nil && stopped && db != nil {
		return fmt.Errorf("%w: %s", ErrEventStopped, name)
	}
	return err
}
