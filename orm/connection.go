package orm

import (
	"context"
	"database/sql"

	"github.com/gabrielsouto/vereda/schema"
)

// Connection reúne o pool e o acesso ao ORM para uma fonte de dados.
type Connection struct {
	DB      *sql.DB
	Queries Queryer
	Dialect Dialect
	Driver  string
	Schema  *schema.Cached
}

// Connections reúne as fontes de dados nomeadas da aplicação.
type Connections map[string]Connection

type connectionsKey struct{}

// WithConnections disponibiliza as conexões no contexto da aplicação.
func WithConnections(ctx context.Context, connections Connections) context.Context {
	return context.WithValue(ctx, connectionsKey{}, connections)
}

// ConnectionFromContext obtém uma fonte de dados por nome.
func ConnectionFromContext(ctx context.Context, name string) (Connection, bool) {
	connections, _ := ctx.Value(connectionsKey{}).(Connections)
	connection, ok := connections[name]
	return connection, ok
}
