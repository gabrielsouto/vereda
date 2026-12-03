package web

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

type Middleware func(http.Handler) http.Handler

// RouteScope agrupa registros por caminho, prefixo de nome e middlewares.
// Novos escopos herdam a configuração do escopo pai.
type RouteScope struct {
	router     *Router
	path       string
	namePrefix string
	middleware []Middleware
}

func (r *Router) Scope(path, namePrefix string) RouteScope {
	return (RouteScope{router: r}).Scope(path, namePrefix)
}

func (r *Router) Prefix(segment string) RouteScope {
	return (RouteScope{router: r}).Prefix(segment)
}

// Scope aninha um caminho local fixo. namePrefix é concatenado literalmente
// aos nomes das rotas, como _namePrefix no CakePHP.
func (s RouteScope) Scope(path, namePrefix string) RouteScope {
	if path != "/" {
		_, err := namedSegments(path)
		if err != nil || strings.HasSuffix(path, "/") || strings.ContainsAny(path, "{} \t\r\n") {
			panic(fmt.Sprintf("web: caminho de escopo inválido %q", path))
		}
		s.path += path
	}
	s.namePrefix += namePrefix
	return s
}

var prefixSegment = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(?:-[A-Za-z0-9]+)*$`)

// Prefix cria um escopo a partir de um segmento, como Admin → /admin e admin:.
// Para prefixos de vários termos, escreva o segmento com hífens.
func (s RouteScope) Prefix(segment string) RouteScope {
	if !prefixSegment.MatchString(segment) {
		panic(fmt.Sprintf("web: prefixo de rota inválido %q", segment))
	}
	slug := strings.ToLower(segment)
	return s.Scope("/"+slug, slug+":")
}

// With inclui middlewares só neste escopo. O pai continua sem a alteração.
func (s RouteScope) With(middleware ...Middleware) RouteScope {
	for _, item := range middleware {
		if item == nil {
			panic("web: middleware de escopo vazio")
		}
	}
	s.middleware = append(slices.Clone(s.middleware), middleware...)
	return s
}

// Handle registra um padrão do ServeMux relativo ao escopo. "/" representa
// o caminho exato do escopo. Um nome vazio registra uma rota sem nome.
func (s RouteScope) Handle(name, pattern string, h http.Handler) {
	s.handle(name, pattern, RouteOptions{}, h)
}

// HandleRoute registra uma rota configurada dentro deste escopo.
func (s RouteScope) HandleRoute(name, pattern string, options RouteOptions, h http.Handler) {
	if strings.TrimSpace(name) == "" {
		panic("web: nome de rota vazio")
	}
	s.handle(name, pattern, options, h)
}

func (s RouteScope) handle(name, pattern string, options RouteOptions, h http.Handler) {
	parts := strings.Fields(pattern)
	if len(parts) == 0 || len(parts) > 2 || !strings.HasPrefix(parts[len(parts)-1], "/") {
		panic(fmt.Sprintf("web: padrão de rota inválido no escopo %q", pattern))
	}
	i := len(parts) - 1
	if strings.Contains(parts[i], "//") || strings.ContainsAny(parts[i], "?#\\") {
		panic(fmt.Sprintf("web: caminho de rota inválido no escopo %q", pattern))
	}
	switch {
	case parts[i] == "/" && s.path != "":
		parts[i] = s.path
	case parts[i] == "/":
		parts[i] = "/{$}"
	default:
		parts[i] = s.path + parts[i]
	}
	for j := len(s.middleware) - 1; j >= 0; j-- {
		h = s.middleware[j](h)
	}
	pattern = strings.Join(parts, " ")
	if name == "" {
		s.router.mux.Handle(s.router.atBase(pattern), h)
		return
	}
	s.router.HandleRoute(s.namePrefix+name, pattern, options, h)
}

// URL busca o nome relativo ao escopo, incluindo os prefixos herdados.
func (s RouteScope) URL(name string, params map[string]string, query url.Values) (string, error) {
	return s.router.URL(s.namePrefix+name, params, query)
}
