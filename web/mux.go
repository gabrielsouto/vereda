package web

import "net/http"

// Mux é o que as rotas geradas pelo bake usam para se registrar. O
// *http.ServeMux o satisfaz, e RouteScope.Mux adapta um escopo do Router,
// como o fallbacks() de um RouteBuilder do Cake.
type Mux interface {
	Handle(pattern string, handler http.Handler)
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

// Mux registra rotas sem nome neste escopo, com os middlewares dele.
func (s RouteScope) Mux() Mux { return scopeMux{s} }

type scopeMux struct{ scope RouteScope }

func (m scopeMux) Handle(pattern string, handler http.Handler) { m.scope.Handle("", pattern, handler) }

func (m scopeMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.scope.Handle("", pattern, http.HandlerFunc(handler))
}
