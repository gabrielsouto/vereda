package web

import (
	"fmt"
	"net/http"
	"regexp"
)

var resourceKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ResourceActions declara as ações REST que a aplicação oferece.
// Um handler vazio deixa a ação fora do recurso.
type ResourceActions struct {
	Index, View, Create, Update, Delete http.Handler
}

// Resources registra um recurso sob o escopo. segment entra no caminho e
// no nome das rotas. key nomeia o parâmetro dos registros deste recurso.
func (s RouteScope) Resources(segment, key string, actions ResourceActions) RouteScope {
	if !prefixSegment.MatchString(segment) || !resourceKey.MatchString(key) {
		panic(fmt.Sprintf("web: recurso ou parâmetro inválido %q, %q", segment, key))
	}
	member := "/{" + key + "}"
	resource := s.Scope("/"+segment, segment+":")
	for _, route := range []struct {
		name, pattern string
		handler       http.Handler
	}{
		{"index", "GET /", actions.Index},
		{"view", "GET " + member, actions.View},
		{"create", "POST /", actions.Create},
		{"update", "PUT " + member, actions.Update},
		{"", "PATCH " + member, actions.Update},
		{"delete", "DELETE " + member, actions.Delete},
	} {
		if route.handler != nil {
			resource.Handle(route.name, route.pattern, route.handler)
		}
	}
	return resource
}

// Member agrupa rotas que recebem o ID do recurso pai. Use nomes diferentes
// para os parâmetros do pai e do filho.
func (s RouteScope) Member(key string) RouteScope {
	if !resourceKey.MatchString(key) {
		panic(fmt.Sprintf("web: parâmetro de recurso inválido %q", key))
	}
	s.path += "/{" + key + "}"
	return s
}
