package orm

import (
	"context"
	"fmt"
	"strings"
)

// InsertMany insere linhas com as mesmas colunas, na ordem declarada. Lotes
// grandes são divididos em comandos dentro de uma transação própria.
// Campos automáticos e regras de entidades ficam a cargo do chamador.
func (t Table[T]) InsertMany(ctx context.Context, columns []string, rows ...[]any) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	// Limite comum ao SQLite, SQL Server e MySQL. Também limita o número de
	// linhas por VALUES às 1000 aceitas no SQL Server.
	const maxParams = 999
	if len(columns) == 0 || len(columns) > maxParams {
		return 0, fmt.Errorf("orm: quantidade inválida de colunas para o lote")
	}
	if err := validateColumnNames(columns); err != nil {
		return 0, err
	}
	for i, row := range rows {
		if len(row) != len(columns) {
			return 0, fmt.Errorf("orm: linha %d do lote exige %d valores", i+1, len(columns))
		}
	}
	if err := t.validateMutation(); err != nil {
		return 0, err
	}
	batchSize := maxParams / len(columns)
	var count int64
	execute := func(db Queryer) error {
		for start := 0; start < len(rows); start += batchSize {
			end := min(start+batchSize, len(rows))
			b := t.style().compiler()
			values := make([]string, 0, end-start)
			for _, row := range rows[start:end] {
				values = append(values, "("+b.expressions(Values(row...))+")")
			}
			statement := "INSERT INTO " + t.style().name(t.Name) + " (" + t.style().columns(columns) + ") VALUES " + strings.Join(values, ", ")
			if b.err!=nil{return b.err}
			n, err := execRows(ctx, db, statement, b.args)
			if err != nil {
				return err
			}
			count += n
		}
		return nil
	}
	var err error
	if len(rows) > batchSize {
		err = transact(ctx, t.DB, true, execute)
	} else {
		err = execute(t.DB)
	}
	if err != nil {
		return 0, err
	}
	return count, nil
}

// UpdateAll altera as linhas do filtro em um comando e reporta o total do driver.
// Como updateAll do Cake, opera diretamente sobre as linhas e seus campos.
func (t Table[T]) UpdateAll(ctx context.Context, where Predicate, columns ...Column) (int64, error) {
	if len(columns) == 0 {
		return 0, nil
	}
	if err := t.validateMutation(); err != nil {
		return 0, err
	}
	names := make([]string, 0, len(columns))
	for _, column := range columns {
		names = append(names, column.Name)
	}
	if err := validateColumnNames(names); err != nil {
		return 0, err
	}
	b := t.style().compiler()
	sets := make([]string, 0, len(columns))
	for _, column := range columns {
		sets = append(sets, t.style().name(column.Name)+" = "+b.expr(Value(column.Value)))
	}
	statement := "UPDATE " + t.style().name(t.Name) + " SET " + strings.Join(sets, ", ") + " WHERE " + b.expr(where.Expr)
	if b.err != nil {
		return 0, b.err
	}
	return execRows(ctx, t.DB, statement, b.args)
}

// DeleteAll apaga as linhas do filtro em um comando e reporta o total do driver.
func (t Table[T]) DeleteAll(ctx context.Context, where Predicate) (int64, error) {
	if err := t.validateMutation(); err != nil {
		return 0, err
	}
	b := t.style().compiler()
	statement := "DELETE FROM " + t.style().name(t.Name) + " WHERE " + b.expr(where.Expr)
	if b.err != nil {
		return 0, b.err
	}
	return execRows(ctx, t.DB, statement, b.args)
}

func (t Table[T]) validateMutation() error {
	if err:=t.validateQuotedTable();err!=nil{return err}
	if t.DB == nil || !identifier.MatchString(t.Name) {
		return fmt.Errorf("orm: operação em lote exige conexão e tabela válidas")
	}
	return nil
}

func validateColumnNames(columns []string) error {
	seen := make(map[string]bool, len(columns))
	for _, name := range columns {
		key := strings.ToLower(name)
		if seen[key] || !identifier.MatchString(name) {
			return fmt.Errorf("orm: coluna inválida ou duplicada %q", name)
		}
		seen[key] = true
	}
	return nil
}

func execRows(ctx context.Context, db Queryer, statement string, args []any) (int64, error) {
	result, err := db.ExecContext(ctx, statement, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
