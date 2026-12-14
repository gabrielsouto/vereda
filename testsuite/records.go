package testsuite

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"github.com/gabrielsouto/vereda/orm"
)

// Record é uma linha de fixture, com as colunas na ordem do INSERT.
type Record []orm.Column

var recordIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Records devolve uma Fixture que insere os registros na tabela, como o
// $records de uma fixture gerada pelo bake do Cake. Um id explícito é
// aceito também no SQL Server (IDENTITY_INSERT).
func Records(d orm.Dialect, table string, records ...Record) Fixture {
	return func(ctx context.Context, db orm.Queryer) error {
		if !recordIdentifier.MatchString(table) {
			return fmt.Errorf("testsuite: tabela inválida %q", table)
		}
		for i, record := range records {
			names := make([]string, len(record))
			params := make([]string, len(record))
			args := make([]any, len(record))
			explicitID := false
			for j, c := range record {
				if !recordIdentifier.MatchString(c.Name) {
					return fmt.Errorf("testsuite: coluna inválida %q", c.Name)
				}
				names[j], params[j], args[j] = c.Name, "@"+c.Name, sql.Named(c.Name, c.Value)
				explicitID = explicitID || c.Name == "id"
			}
			statement := "INSERT INTO " + table + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(params, ", ") + ")"
			if explicitID {
				statement = d.ExplicitIdentity(table, statement)
			}
			if _, err := db.ExecContext(ctx, statement, args...); err != nil {
				return fmt.Errorf("testsuite: registro %d de %s: %w", i+1, table, err)
			}
		}
		return nil
	}
}
