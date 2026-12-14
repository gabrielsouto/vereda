package orm

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
)

// CounterCache mantém a contagem de registros dependentes em cada dono.
// Os identificadores vêm do esquema da aplicação.
type CounterCache struct {
	Owners     string
	Column     string
	Dependents string
	ForeignKey string
	// BindingKey é a coluna única do dono referenciada por ForeignKey.
	// Quando vazia, a convenção é id.
	BindingKey string
	// Counts acrescenta contadores à coluna simples Column. Quando Column
	// está vazio, Counts declara todos os contadores.
	Counts []CounterField
}

// CounterField conta todas as linhas do dono ou as que atendem ao filtro.
type CounterField struct {
	Column string
	Filter Predicate
}

func (c CounterCache) bindingKey() string {
	if c.BindingKey == "" {
		return "id"
	}
	return c.BindingKey
}

// Rebuild atualiza os contadores dos donos em ordem da chave de ligação. Uma
// página zero percorre todas as páginas e é adequada para executar novamente
// uma recomputação interrompida. Cada lote usa a conexão fornecida pelo caller.
func (c CounterCache) Rebuild(ctx context.Context, db Queryer, dialect Dialect, limit, page int) error {
	if _, err := c.fields(); err != nil {
		return err
	}
	if dialect.limit == nil || limit < 1 || page < 0 {
		return fmt.Errorf("orm: dialeto, limite ou página inválidos para recomputar contadores")
	}
	key := c.bindingKey()
	statement := dialect.limit("SELECT " + key + " FROM " + c.Owners + " ORDER BY " + key)
	for current := max(page, 1); ; current++ {
		if current-1 > math.MaxInt/limit {
			return fmt.Errorf("orm: página excede o intervalo da recomputação")
		}
		ids, err := counterOwners(ctx, db, statement, limit, (current-1)*limit)
		if err != nil {
			return err
		}
		if err := refreshCounters(ctx, db, c, ids); err != nil {
			return err
		}
		if page > 0 || len(ids) < limit {
			return nil
		}
		if current == math.MaxInt {
			return fmt.Errorf("orm: página excede o intervalo da recomputação")
		}
	}
}

func counterOwners(ctx context.Context, db Queryer, query string, limit, offset int) ([]any, error) {
	rows, err := db.QueryContext(ctx, query, sql.Named("limit", limit), sql.Named("offset", offset))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []any
	for rows.Next() {
		// Preserve o tipo retornado pelo driver, inclusive códigos com zeros.
		var id any
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Refresh recalcula os donos afetados usando a conexão da gravação.
// Numa transferência, informe o dono anterior e o novo.
func (c CounterCache) Refresh(ctx context.Context, db Queryer, owners ...int64) error {
	return refreshCounters(ctx, db, c, orderedOwners(owners))
}

// RefreshStrings atualiza donos identificados por códigos textuais.
func (c CounterCache) RefreshStrings(ctx context.Context, db Queryer, owners ...string) error {
	return refreshCounters(ctx, db, c, orderedOwners(owners))
}

func refreshCounters[K any](ctx context.Context, db Queryer, c CounterCache, owners []K) error {
	fields, err := c.fields()
	if err != nil {
		return err
	}
	b := selectSQL{}
	sets := make([]string, 0, len(fields))
	for _, field := range fields {
		condition := c.ForeignKey + " = @owner"
		if field.Filter.write != nil {
			condition += " AND (" + b.expr(field.Filter.Expr) + ")"
		}
		sets = append(sets, field.Column+" = (SELECT COUNT(*) FROM "+c.Dependents+" WHERE "+condition+")")
	}
	if b.err != nil {
		return b.err
	}
	statement := "UPDATE " + c.Owners + " SET " + strings.Join(sets, ", ") + " WHERE " + c.bindingKey() + " = @owner"
	args := append(b.args, sql.Named("owner", int64(0)))
	for _, id := range owners {
		args[len(args)-1] = sql.Named("owner", id)
		if _, err := db.ExecContext(ctx, statement, args...); err != nil {
			return err
		}
	}
	return nil
}

// Lock bloqueia os donos em ordem de ID na conexão da transação. Chame antes
// de alterar os dependentes quando escritores concorrentes mantêm os contadores.
func (c CounterCache) Lock(ctx context.Context, db Queryer, owners ...int64) error {
	return lockCounters(ctx, db, c, orderedOwners(owners))
}

// LockStrings bloqueia donos por código textual na transação da gravação.
func (c CounterCache) LockStrings(ctx context.Context, db Queryer, owners ...string) error {
	return lockCounters(ctx, db, c, orderedOwners(owners))
}

func lockCounters[K any](ctx context.Context, db Queryer, c CounterCache, owners []K) error {
	fields, err := c.fields()
	if err != nil {
		return err
	}
	table := Table[any]{DB: db, KeyColumns: []string{c.bindingKey()}, Projection: Projection[any]{Name: c.Owners}}
	for _, id := range owners {
		if err := table.LockByKey(ctx, fields[0].Column, Key{id}); err != nil {
			return err
		}
	}
	return nil
}

func (c CounterCache) fields() ([]CounterField, error) {
	for _, name := range []string{c.Owners, c.Dependents, c.ForeignKey, c.bindingKey()} {
		if !identifier.MatchString(name) {
			return nil, fmt.Errorf("orm: identificador inválido no CounterCache %q", name)
		}
	}
	fields := c.Counts
	if c.Column != "" {
		fields = append([]CounterField{{Column: c.Column}}, fields...)
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("orm: CounterCache exige pelo menos uma coluna")
	}
	names := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, field.Column)
	}
	if err := validateColumnNames(names); err != nil {
		return nil, err
	}
	return fields, nil
}

func orderedOwners[K int64 | string](owners []K) []K {
	ids := slices.Clone(owners)
	slices.Sort(ids)
	return slices.Compact(ids)
}
