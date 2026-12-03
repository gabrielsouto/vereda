package web

import (
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
)

// Router registra rotas com nome em um ServeMux e gera URLs para essas rotas.
// Registre as rotas na inicialização, antes de atender requisições.
type Router struct {
	mux          *http.ServeMux
	basePath     string
	named        map[string]*configuredRoute
	destinations map[Destination][]*configuredRoute
	variants     map[string]*routeVariants
}

type routeSegment struct {
	literal string
	key     string
}

func NewRouter(mux *http.ServeMux) *Router {
	return NewRouterAt(mux, "")
}

// NewRouterAt registra e gera caminhos sob uma base fixa, como /portal.
func NewRouterAt(mux *http.ServeMux, basePath string) *Router {
	if basePath == "" {
		basePath = "/"
	}
	base := (RouteScope{}).Scope(basePath, "").path
	return &Router{
		mux: mux, basePath: base, named: make(map[string]*configuredRoute),
		destinations: make(map[Destination][]*configuredRoute),
		variants:     make(map[string]*routeVariants),
	}
}

func (r *Router) atBase(pattern string) string {
	parts := strings.Fields(pattern)
	parts[len(parts)-1] = r.basePath + parts[len(parts)-1]
	return strings.Join(parts, " ")
}

// Handle registra um padrão local do ServeMux, como "GET /articles/{slug}".
// Rotas com nome aceitam parâmetros de um único segmento. Configurações
// inválidas ou duplicadas causam panic na inicialização, como no ServeMux.
func (r *Router) Handle(name, pattern string, h http.Handler) {
	r.HandleRoute(name, pattern, RouteOptions{}, h)
}

// URL gera um caminho e uma query string opcionais para uma rota registrada.
// Todos os parâmetros de caminho precisam ser fornecidos, sem chaves extras.
func (r *Router) URL(name string, params map[string]string, query url.Values) (string, error) {
	return r.URLForName(name, RouteURL{Params: params, Query: query})
}

// AssetURL gera a URL de um arquivo relativo à raiz pública do Router.
// O caminho usa barras e cada segmento é escapado para uso em uma URL.
func (r *Router) AssetURL(file string) (string, error) {
	if file == "." || !fs.ValidPath(file) || strings.ContainsAny(file, "\\\x00") {
		return "", fmt.Errorf("web: caminho de recurso estático inválido %q", file)
	}
	base := ""
	if r.basePath != "" {
		segments, err := namedSegments(r.basePath)
		if err != nil {
			return "", err
		}
		base, err = (&configuredRoute{segments: segments}).path(nil)
		if err != nil {
			return "", err
		}
	}
	segments := strings.Split(file, "/")
	for i, segment := range segments {
		segments[i] = escapeSegment(segment)
	}
	return base + "/" + strings.Join(segments, "/"), nil
}

func (route *configuredRoute) path(params map[string]string) (string, error) {
	var result strings.Builder
	used := 0
	for _, segment := range route.segments {
		result.WriteByte('/')
		if segment.key == "" {
			result.WriteString(segment.literal)
			continue
		}
		value := params[segment.key]
		if value == "" {
			return "", fmt.Errorf("web: falta o parâmetro %q da rota %q", segment.key, route.name)
		}
		if pattern := route.patterns[segment.key]; pattern != nil && !pattern.MatchString(value) {
			return "", fmt.Errorf("web: valor inválido para %q na rota %q", segment.key, route.name)
		}
		result.WriteString(escapeSegment(value))
		used++
	}
	if used != len(params) {
		return "", fmt.Errorf("web: parâmetros extras na rota %q", route.name)
	}
	if route.extension != "" {
		result.WriteByte('.')
		result.WriteString(route.extension)
	}
	return result.String(), nil
}

func namedSegments(pattern string) ([]routeSegment, error) {
	parts := strings.Fields(pattern)
	if len(parts) == 0 || len(parts) > 2 {
		return nil, fmt.Errorf("web: padrão de rota inválido %q", pattern)
	}
	path := parts[len(parts)-1]
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "//") || strings.ContainsAny(path, "?#\\") {
		return nil, fmt.Errorf("web: rota com nome precisa de caminho local: %q", pattern)
	}
	parts = strings.Split(path[1:], "/")
	segments := make([]routeSegment, len(parts))
	for i, part := range parts {
		switch {
		case part == "{$}" && i == len(parts)-1:
			// O terminador do ServeMux representa a barra final.
		case strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}"):
			key := part[1 : len(part)-1]
			if key == "" || strings.ContainsAny(key, "{}.$") {
				return nil, fmt.Errorf("web: parâmetro de rota inválido %q", part)
			}
			segments[i].key = key
		case strings.ContainsAny(part, "{}") || part == "." || part == "..":
			return nil, fmt.Errorf("web: segmento de rota inválido %q", part)
		default:
			decoded, err := url.PathUnescape(part)
			if err != nil {
				return nil, fmt.Errorf("web: segmento de rota %q: %w", part, err)
			}
			segments[i].literal = escapeSegment(decoded)
		}
	}
	return segments, nil
}

func escapeSegment(value string) string {
	switch value {
	case ".":
		return "%2E"
	case "..":
		return "%2E%2E"
	default:
		return url.PathEscape(value)
	}
}
