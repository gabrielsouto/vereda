package orm

import (
	"context"
	"database/sql"
	"fmt"
)

// ContextQueryer devolve um Queryer que resolve, a cada chamada, a conexão
// name guardada no contexto por WithConnections. Serve para montar Tables
// na inicialização das rotas, antes de as conexões existirem, como o
// TableLocator do Cake, que só abre a conexão no primeiro uso.
func ContextQueryer(name string) TxQueryer { return contextQueryer(name) }

type contextQueryer string

func (c contextQueryer) queries(ctx context.Context) (Queryer, error) {
	connection, ok := ConnectionFromContext(ctx, string(c))
	if !ok || connection.Queries == nil {
		return nil, fmt.Errorf("orm: conexão %q ausente no contexto da requisição", string(c))
	}
	return connection.Queries, nil
}

func (c contextQueryer) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	q, err := c.queries(ctx)
	if err != nil {
		return nil, err
	}
	return q.QueryContext(ctx, query, args...)
}

func (c contextQueryer) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	q, err := c.queries(ctx)
	if err != nil {
		return nil, err
	}
	return q.ExecContext(ctx, query, args...)
}

func (c contextQueryer) BeginQueryer(ctx context.Context) (Queryer, *sql.Tx, error) {
	q, err := c.queries(ctx)
	if err != nil {
		return nil, nil, err
	}
	switch d := q.(type) {
	case TxQueryer:
		return d.BeginQueryer(ctx)
	case txBeginner:
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			return nil, nil, err
		}
		return tx, tx, nil
	}
	return q, nil, nil
}
