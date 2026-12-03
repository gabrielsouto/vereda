// Package testsuite oferece ferramentas para testar aplicações Vereda.
package testsuite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/gabrielsouto/vereda/orm"
)

// Fixture prepara dados de teste dentro da transação do caso.
type Fixture func(context.Context, orm.Queryer) error

// WithFixtures executa um caso em uma transação e sempre faz rollback.
// Use a conexão entregue aos callbacks na aplicação sob teste.
func WithFixtures(ctx context.Context, db *sql.DB, fixtures []Fixture, run func(context.Context, orm.Queryer) error) (err error) {
	if db == nil || run == nil {
		return errors.New("testsuite: informe banco e caso de teste")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("testsuite: abrir transação da fixture: %w", err)
	}
	defer func() {
		if rollback := tx.Rollback(); rollback != nil && !errors.Is(rollback, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("testsuite: rollback da fixture: %w", rollback))
		}
		if ctxErr := ctx.Err(); ctxErr != nil && !errors.Is(err, ctxErr) {
			err = errors.Join(err, ctxErr)
		}
	}()
	// O tipo concreto só oferece operações de consulta e escrita. O controle
	// do commit e do rollback fica com WithFixtures.
	conn := fixtureConn{Queryer: tx}
	for i, fixture := range fixtures {
		if fixture == nil {
			return fmt.Errorf("testsuite: fixture %d vazia", i+1)
		}
		if err := fixture(ctx, conn); err != nil {
			return fmt.Errorf("testsuite: preparar fixture %d: %w", i+1, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return run(ctx, conn)
}

type fixtureConn struct{ orm.Queryer }
