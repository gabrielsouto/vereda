package orm

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// CounterCache mantém a contagem de registros dependentes em cada dono.
// Os identificadores vêm do esquema da aplicação.
type CounterCache struct {
	Owners     string
	Column     string
	Dependents string
	ForeignKey string
}

// Refresh recalcula os donos afetados usando a conexão da gravação.
// Numa transferência, informe o dono anterior e o novo.
func (c CounterCache) Refresh(ctx context.Context, db Queryer, owners ...int64) error {
	for _, name := range []string{c.Owners, c.Column, c.Dependents, c.ForeignKey} {
		if !identifier.MatchString(name) {
			return fmt.Errorf("orm: identificador inválido no CounterCache %q", name)
		}
	}
	statement := "UPDATE " + c.Owners + " SET " + c.Column +
		" = (SELECT COUNT(*) FROM " + c.Dependents + " WHERE " + c.ForeignKey + " = @owner)" +
		" WHERE id = @owner"
	ids := slices.Clone(owners)
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if _, err := db.ExecContext(ctx, statement, sql.Named("owner", id)); err != nil {
			return err
		}
	}
	return nil
}
