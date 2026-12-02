package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Router registra rotas com nome em um ServeMux e gera URLs para essas rotas.
// Registre as rotas na inicialização, antes de atender requisições.
type Router struct {
	mux   *http.ServeMux
	named map[string][]routeSegment
}

type routeSegment struct {
	literal string
	key     string
}

func NewRouter(mux *http.ServeMux) *Router {
	return &Router{mux: mux, named: make(map[string][]routeSegment)}
}

// Handle registra um padrão local do ServeMux, como "GET /articles/{slug}".
// Rotas com nome aceitam parâmetros de um único segmento. Configurações
// inválidas ou duplicadas causam panic na inicialização, como no ServeMux.
func (r *Router) Handle(name, pattern string, h http.Handler) {
	if strings.TrimSpace(name) == "" {
		panic("web: nome de rota vazio")
	}
	if _, exists := r.named[name]; exists {
		panic(fmt.Sprintf("web: nome de rota duplicado %q", name))
	}
	segments, err := namedSegments(pattern)
	if err != nil {
		panic(err)
	}
	r.mux.Handle(pattern, h)
	r.named[name] = segments
}

// URL gera um caminho e uma query string opcionais para uma rota registrada.
// Todos os parâmetros de caminho precisam ser fornecidos, sem chaves extras.
func (r *Router) URL(name string, params map[string]string, query url.Values) (string, error) {
	segments, ok := r.named[name]
	if !ok {
		return "", fmt.Errorf("web: rota %q não encontrada", name)
	}
	var result strings.Builder
	used := 0
	for _, segment := range segments {
		result.WriteByte('/')
		if segment.key == "" {
			result.WriteString(segment.literal)
			continue
		}
		value := params[segment.key]
		if value == "" {
			return "", fmt.Errorf("web: falta o parâmetro %q da rota %q", segment.key, name)
		}
		result.WriteString(escapeSegment(value))
		used++
	}
	if used != len(params) {
		return "", fmt.Errorf("web: parâmetros extras na rota %q", name)
	}
	if encoded := query.Encode(); encoded != "" {
		result.WriteByte('?')
		result.WriteString(encoded)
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
