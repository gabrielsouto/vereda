package orm

import (
	"context"
	"database/sql"
	"time"
)

// QueryObservation contains only operational metadata, never SQL or arguments.
type QueryObservation struct {
	Operation string
	Duration time.Duration
	Failed bool
}

// ObserveQueries instruments reads and writes, including transactions.
func ObserveQueries(db Queryer, observe func(context.Context, QueryObservation)) Queryer {
	if db == nil || observe == nil { return db }
	return observedQueries{db: db, observe: observe}
}

type observedQueries struct {
	db Queryer
	observe func(context.Context, QueryObservation)
}

func (o observedQueries) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	start := time.Now()
	rows, err := o.db.QueryContext(ctx, q, args...)
	o.observe(ctx, QueryObservation{"query", time.Since(start), err != nil})
	return rows, err
}

func (o observedQueries) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	start := time.Now()
	result, err := o.db.ExecContext(ctx, q, args...)
	o.observe(ctx, QueryObservation{"exec", time.Since(start), err != nil})
	return result, err
}

func (o observedQueries) BeginQueryer(ctx context.Context) (Queryer, *sql.Tx, error) {
	var q Queryer
	var tx *sql.Tx
	var err error
	switch d := o.db.(type) {
	case TxQueryer:
		q, tx, err = d.BeginQueryer(ctx)
	case txBeginner:
		tx, err = d.BeginTx(ctx, nil)
		q = tx
	default:
		return o, nil, nil
	}
	if err != nil || tx == nil { return o, tx, err }
	return observedQueries{db:q, observe:o.observe}, tx, nil
}
