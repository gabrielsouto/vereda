package view

import "net/http"

// Cell fornece os dados de um fragmento para a requisição atual.
// O template usa {{template "cell/nome" (cell "nome")}}.
type Cell func(*http.Request) (any, error)

// NewCell adapta um carregador tipado para o registro de Cells.
func NewCell[T any](load func(*http.Request) (T, error)) Cell {
	return func(r *http.Request) (any, error) { return load(r) }
}
