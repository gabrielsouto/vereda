package orm

import (
	"context"
	"database/sql"
	"log/slog"
	"time"
)

// QueriesChannel é o canal dos registros de SQL, como o escopo
// cake.database.queries do CakePHP.
const QueriesChannel = "queries"

// LogQueries registra cada comando enviado por db no logger, em nível Debug
// e no canal queries, com a duração e o erro, como a opção 'log' => true da
// conexão no CakePHP. Os valores dos parâmetros não vão ao log, só a
// quantidade: o SQL fica legível sem expor dados de login ou pessoais. O
// contexto da chamada segue para o logger, que pode acrescentar o
// identificador da requisição. As transações abertas pelo ORM continuam
// registradas.
func LogQueries(db Queryer, logger *slog.Logger) Queryer {
	if logger == nil {
		return db
	}
	return loggedQueries{db: db, logger: logger}
}

type loggedQueries struct {
	db     Queryer
	logger *slog.Logger
}

func (l loggedQueries) record(ctx context.Context, statement string, args []any, started time.Time, err error) {
	if !l.logger.Enabled(ctx, slog.LevelDebug) {
		return
	}
	attrs := []slog.Attr{
		slog.String("channel", QueriesChannel), slog.String("sql", statement),
		slog.Int("params", len(args)), slog.Float64("ms", float64(time.Since(started).Microseconds())/1000),
	}
	if err != nil {
		attrs = append(attrs, slog.String("error", err.Error()))
	}
	l.logger.LogAttrs(ctx, slog.LevelDebug, "consulta SQL", attrs...)
}

func (l loggedQueries) QueryContext(ctx context.Context, statement string, args ...any) (*sql.Rows, error) {
	started := time.Now()
	rows, err := l.db.QueryContext(ctx, statement, args...)
	l.record(ctx, statement, args, started, err)
	return rows, err
}

func (l loggedQueries) ExecContext(ctx context.Context, statement string, args ...any) (sql.Result, error) {
	started := time.Now()
	result, err := l.db.ExecContext(ctx, statement, args...)
	l.record(ctx, statement, args, started, err)
	return result, err
}

func (l loggedQueries) BeginQueryer(ctx context.Context) (Queryer, *sql.Tx, error) {
	var q Queryer
	var tx *sql.Tx
	var err error
	switch d := l.db.(type) {
	case TxQueryer:
		q, tx, err = d.BeginQueryer(ctx)
	case txBeginner:
		tx, err = d.BeginTx(ctx, nil)
		q = tx
	default:
		return l, nil, nil
	}
	if err != nil || tx == nil {
		return l, tx, err
	}
	return loggedQueries{db: q, logger: l.logger}, tx, nil
}
