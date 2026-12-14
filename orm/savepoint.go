package orm

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/gabrielsouto/vereda/migrate"
)

var savepointSequence atomic.Uint64

// WithSavepoint delimita uma etapa reversível dentro de uma transação já
// aberta pelo ORM ou por database/sql. Um erro ou panic em work desfaz só a
// etapa. O chamador controla o commit da transação externa. O uso deve ser
// sequencial na mesma transação; DDL que confirma implicitamente no MySQL e
// transações tornadas irrecuperáveis pelo banco não admitem esse contrato.
func WithSavepoint(ctx context.Context, tx Queryer, dialect migrate.Dialect, work func(Queryer) error) (err error) {
	if !inTransaction(tx) {
		return ErrTransactionRequired
	}
	if work == nil {
		return errors.New("orm: savepoint exige uma função")
	}
	name := "vereda_sp_" + strconv.FormatUint(savepointSequence.Add(1), 16)
	create, rollback, release := "SAVEPOINT "+name, "ROLLBACK TO SAVEPOINT "+name, "RELEASE SAVEPOINT "+name
	switch dialect {
	case migrate.SQLite, migrate.MySQL, migrate.PostgreSQL:
	case migrate.SQLServer:
		create, rollback, release = "SAVE TRANSACTION "+name, "ROLLBACK TRANSACTION "+name, ""
	default:
		return fmt.Errorf("orm: dialeto de savepoint desconhecido %q", dialect)
	}
	if _, err = tx.ExecContext(ctx, create); err != nil {
		return fmt.Errorf("orm: criar savepoint: %w", err)
	}

	complete := false
	defer func() {
		if complete {
			return
		}
		// O contexto da etapa pode ter expirado, mas a transação externa
		// ainda estar ativa. Tente restaurá-la antes de devolver o erro.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, rollbackErr := tx.ExecContext(cleanup, rollback); rollbackErr != nil {
			err = errors.Join(err, fmt.Errorf("orm: reverter savepoint (reverta a transação externa): %w", rollbackErr))
			return
		}
		if release != "" {
			if _, releaseErr := tx.ExecContext(cleanup, release); releaseErr != nil {
				err = errors.Join(err, fmt.Errorf("orm: liberar savepoint após rollback: %w", releaseErr))
			}
		}
	}()
	if err = work(tx); err != nil {
		return err
	}
	if release != "" {
		if _, err = tx.ExecContext(ctx, release); err != nil {
			return fmt.Errorf("orm: liberar savepoint: %w", err)
		}
	}
	complete = true
	return nil
}
