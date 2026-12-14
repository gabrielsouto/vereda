package orm

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// MySQL usa LIMIT/OFFSET, como o SQLite. O driver do MySQL não aceita
// parâmetros nomeados; abra a conexão com Positional.
var MySQL = Dialect{limit: SQLite.limit, setAll:true, quoteIdentifier: func(s string) string { return "`" + s + "`" }}

// PostgreSQL usa LIMIT/OFFSET e RETURNING para devolver a identidade.
var PostgreSQL = Dialect{limit: SQLite.limit, returningIdentity: true, setAll:true, quoteIdentifier: SQLite.quoteIdentifier}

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
	var out strings.Builder
	out.Grow(len(query))
	for i := 0; i < len(query); {
		start := i
		switch {
		case query[i] == '\'' || query[i] == '"' || query[i] == 0x60:
			// Aspas duplicadas e escapes do modo SQL padrão do MySQL.
			end, err := mysqlQuotedEnd(query, i)
			if err != nil {
				return "", nil, err
			}
			i = end
		case query[i] == '#' || (strings.HasPrefix(query[i:], "--") &&
			i+2 < len(query) && mysqlSpace(query[i+2])):
			if end := strings.IndexByte(query[i:], '\n'); end >= 0 {
				i += end + 1
			} else {
				i = len(query)
			}
		case strings.HasPrefix(query[i:], "/*"):
			end := strings.Index(query[i+2:], "*/")
			if end < 0 {
				return "", nil, fmt.Errorf("orm: comentário SQL não terminado")
			}
			i += end + 4
		case strings.HasPrefix(query[i:], "@@"):
			// Variáveis de sistema do MySQL não são binds do ORM.
			i += 2
		case query[i] == '@' && i+1 < len(query) && paramStart(query[i+1]):
			i += 2
			for i < len(query) && (paramStart(query[i]) || query[i] >= '0' && query[i] <= '9') {
				i++
			}
			name := query[start+1 : i]
			v, ok := named[name]
			if !ok {
				return "", nil, fmt.Errorf("orm: parâmetro @%s sem valor", name)
			}
			ordered = append(ordered, v)
			out.WriteByte('?')
			continue
		case query[i] == '?':
			return "", nil, fmt.Errorf("orm: parâmetros nomeados e posicionais misturados")
		default:
			i++
		}
		out.WriteString(query[start:i])
	}
	return out.String(), ordered, nil
}

func paramStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func mysqlSpace(c byte) bool { return c <= ' ' || c == 0x7f }

func mysqlQuotedEnd(query string, start int) (int, error) {
	quote := query[start]
	for i := start + 1; i < len(query); i++ {
		if query[i] == '\\' && quote != 0x60 {
			i++
			continue
		}
		if query[i] != quote {
			continue
		}
		if i+1 < len(query) && query[i+1] == quote {
			i++
			continue
		}
		return i + 1, nil
	}
	return 0, fmt.Errorf("orm: aspas SQL não terminadas")
}
