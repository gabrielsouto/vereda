// Package diagnostics coleta tempos de consultas durante uma operação explícita.
package diagnostics

import (
	"context"
	"database/sql"
	"slices"
	"sync"
	"time"

	"github.com/gabrielsouto/vereda/orm"
)

type Query struct {
	Statement  string `json:"statement"`
	DurationUS int64  `json:"duration_us"`
}

// Trace pertence a uma requisição. Registra o SQL entregue ao driver, sem
// parâmetros. Use consultas parametrizadas para preservar dados de entrada.
type Trace struct {
	mu      sync.Mutex
	queries []Query
}

func (t *Trace) Queries() []Query {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.queries)
}

// Reads instrumenta consultas SQL. A duração mede a chamada a QueryContext,
// até a obtenção do cursor pelo chamador.
func (t *Trace) Reads(db orm.Queryer) orm.Queryer {
	return reader{Queryer: db, trace: t}
}

type reader struct {
	orm.Queryer
	trace *Trace
}

func (r reader) QueryContext(ctx context.Context, statement string, args ...any) (*sql.Rows, error) {
	started := time.Now()
	rows, err := r.Queryer.QueryContext(ctx, statement, args...)
	q := Query{Statement: statement, DurationUS: time.Since(started).Microseconds()}
	r.trace.mu.Lock()
	r.trace.queries = append(r.trace.queries, q)
	r.trace.mu.Unlock()
	return rows, err
}
