package orm

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"
)

// MySQL usa LIMIT/OFFSET, como o SQLite. O driver do MySQL não aceita
// parâmetros nomeados; abra a conexão com Positional.
var MySQL = Dialect{limit: SQLite.limit}

// PostgreSQL usa LIMIT/OFFSET e RETURNING para devolver a identidade.
var PostgreSQL = Dialect{limit: SQLite.limit, returningIdentity: true}

var namedParam = regexp.MustCompile(`@([A-Za-z_][A-Za-z0-9_]*)`)

// Positional adapta uma conexão cujo driver só aceita "?" (o go-sql-driver/mysql).
// O ORM escreve @title e passa sql.Named("title", ...); aqui cada @nome vira ?
// e os valores seguem na ordem em que aparecem no SQL, como o Cake faz ao
// preparar a consulta para cada driver.
func Positional(db *sql.DB) Queryer { return positional{db: db, bind: rebind} }

// PostgreSQLQueries adapta os parâmetros do ORM para um pool PostgreSQL.
// Consultas com parâmetros nativos ($1, $2, …) passam diretamente ao driver.
func PostgreSQLQueries(db *sql.DB) Queryer { return positional{db: db, bind: rebindPostgreSQL} }

type positional struct {
	bind func(string, []any) (string, []any, error)
	db   interface {
		QueryContext(context.Context, string, ...any) (*sql.Rows, error)
		ExecContext(context.Context, string, ...any) (sql.Result, error)
	}
}

func (p positional) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	q, a, err := p.bind(query, args)
	if err != nil {
		return nil, err
	}
	return p.db.QueryContext(ctx, q, a...)
}

func (p positional) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	q, a, err := p.bind(query, args)
	if err != nil {
		return nil, err
	}
	return p.db.ExecContext(ctx, q, a...)
}

// BeginQueryer abre uma transação que continua traduzindo os parâmetros.
func (p positional) BeginQueryer(ctx context.Context) (Queryer, *sql.Tx, error) {
	db, ok := p.db.(*sql.DB)
	if !ok {
		return p, nil, nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	return positional{db: tx, bind: p.bind}, tx, nil
}

func rebindPostgreSQL(query string, args []any) (string, []any, error) {
	named := make(pgx.StrictNamedArgs)
	for _, arg := range args {
		if value, ok := arg.(sql.NamedArg); ok {
			named[value.Name] = value.Value
		}
	}
	if len(named) == 0 {
		return query, args, nil
	}
	for _, arg := range args {
		if _, ok := arg.(sql.NamedArg); !ok {
			return "", nil, fmt.Errorf("orm: parâmetros nomeados e posicionais misturados")
		}
	}
	return named.RewriteQuery(context.Background(), nil, query, nil)
}

func rebind(query string, args []any) (string, []any, error) {
	named := map[string]any{}
	var plain []any
	for _, a := range args {
		if n, ok := a.(sql.NamedArg); ok {
			named[n.Name] = n.Value
		} else {
			plain = append(plain, a)
		}
	}
	if len(named) == 0 {
		return query, args, nil
	}
	if len(plain) > 0 {
		return "", nil, fmt.Errorf("orm: parâmetros nomeados e posicionais misturados")
	}
	var ordered []any
	var missing string
	out := namedParam.ReplaceAllStringFunc(query, func(m string) string {
		v, ok := named[m[1:]]
		if !ok {
			missing = m
		}
		ordered = append(ordered, v)
		return "?"
	})
	if missing != "" {
		return "", nil, fmt.Errorf("orm: parâmetro %s sem valor", missing)
	}
	return out, ordered, nil
}
