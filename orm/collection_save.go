package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrDuplicateAssociationKey indica que uma coleção enviada repete uma chave.
var ErrDuplicateAssociationKey = errors.New("orm: chave repetida na coleção")

// CollectionPlan descreve como reconciliar os filhos de uma raiz já bloqueada.
// Save recebe nil em previous para um filho novo, ou a linha atual para edição.
type CollectionPlan[I, R any, K comparable] struct {
	Current    func(context.Context, Queryer) ([]R, error)
	InputKey   func(I) K
	CurrentKey func(R) K
	Save       func(context.Context, Queryer, I, *R) error
	Delete     func(context.Context, Queryer, R) error
}

// ReplaceCollection mantém uma coleção omitida (nil) intacta. Uma slice
// vazia presente remove seus filhos. Use a conexão da transação de SaveGraph.
func ReplaceCollection[I, R any, K comparable](ctx context.Context, tx Queryer, input []I, plan CollectionPlan[I, R, K]) error {
	return reconcileCollection(ctx,tx,input,plan,true)
}

// AppendCollection upserts submitted children without deleting omitted children.
// Like ReplaceCollection, the caller owns the transaction and root lock.
func AppendCollection[I,R any,K comparable](ctx context.Context,tx Queryer,input []I,plan CollectionPlan[I,R,K])error{
	return reconcileCollection(ctx,tx,input,plan,false)
}

func reconcileCollection[I,R any,K comparable](ctx context.Context,tx Queryer,input []I,plan CollectionPlan[I,R,K],replace bool)error{
	if input==nil||!replace&&len(input)==0{return nil}
	if !inTransaction(tx) {
		return ErrTransactionRequired
	}
	if plan.Current == nil || plan.InputKey == nil || plan.CurrentKey == nil || plan.Save == nil || (replace && plan.Delete == nil) {
		return fmt.Errorf("orm: plano incompleto de gravação de coleção")
	}
	seen := make(map[K]bool, len(input))
	for _, child := range input {
		key := plan.InputKey(child)
		if seen[key] {
			return ErrDuplicateAssociationKey
		}
		seen[key] = true
	}
	current, err := plan.Current(ctx, tx)
	if err != nil {
		return err
	}
	existing := make(map[K]*R, len(current))
	for i := range current {
		key:=plan.CurrentKey(current[i])
		if existing[key]!=nil{return ErrDuplicateAssociationKey}
		existing[key] = &current[i]
	}
	for _, child := range input {
		if err := plan.Save(ctx, tx, child, existing[plan.InputKey(child)]); err != nil {
			return err
		}
	}
	if !replace{return nil}
	for _, row := range current {
		if !seen[plan.CurrentKey(row)] {
			if err := plan.Delete(ctx, tx, row); err != nil {
				return err
			}
		}
	}
	return nil
}

// LockByKey serializa os escritores de uma raiz antes de ler suas associações.
// A coluna deve permitir UPDATE, pois o bloqueio usa SET coluna = coluna na
// transação. A existência da linha deve ser conferida pela leitura seguinte.
func (t Table[T]) LockByKey(ctx context.Context, column string, key Key) error {
	if !inTransaction(t.DB) {
		return ErrTransactionRequired
	}
	if !identifier.MatchString(t.Name) || !identifier.MatchString(column) {
		return fmt.Errorf("orm: tabela ou coluna de bloqueio inválida")
	}
	where, err := t.keyPredicate(key)
	if err != nil {
		return err
	}
	b := t.style().compiler()
	statement := "UPDATE " + t.style().name(t.Name) + " SET " + t.style().name(column) + " = " + t.style().name(column) + " WHERE " + b.expr(where.Expr)
	if b.err != nil {
		return b.err
	}
	_, err = t.DB.ExecContext(ctx, statement, b.args...)
	return err
}

func inTransaction(db Queryer) bool {
	for {
		switch d := db.(type) {
		case positional:
			if inner, ok := d.db.(Queryer); ok {
				db = inner
				continue
			}
			return false
		case loggedQueries:
			db = d.db
			continue
		case observedQueries:
			db = d.db
			continue
		case *sql.Tx:
			return d != nil
		}
		return false
	}
}
