package web

import (
	"errors"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"weak"
)

// RouteInfo descreve uma rota com nome, como uma linha de "bin/cake routes".
type RouteInfo struct {
	Name string
	// Method fica vazio quando a rota aceita qualquer método.
	Method string
	// Path é o caminho com os parâmetros entre chaves, com escopo e base.
	Path        string
	Host        string
	Extension   string
	Destination Destination
	// Pattern é o padrão registrado no ServeMux.
	Pattern string

	segments []routeSegment
	patterns map[string]*regexp.Regexp
	pass     []string
}

// routeTable guarda só dados das rotas, sem handlers: o registro não
// mantém o ServeMux vivo.
type routeTable struct {
	mu     sync.Mutex
	routes []RouteInfo
}

var tables struct {
	sync.Mutex
	byMux map[weak.Pointer[http.ServeMux]]*routeTable
}

func tableFor(mux *http.ServeMux) *routeTable {
	key := weak.Make(mux)
	tables.Lock()
	defer tables.Unlock()
	if tables.byMux == nil {
		tables.byMux = make(map[weak.Pointer[http.ServeMux]]*routeTable)
	}
	table := tables.byMux[key]
	if table == nil {
		table = &routeTable{}
		tables.byMux[key] = table
		runtime.AddCleanup(mux, func(key weak.Pointer[http.ServeMux]) {
			tables.Lock()
			delete(tables.byMux, key)
			tables.Unlock()
		}, key)
	}
	return table
}

func (t *routeTable) add(info RouteInfo) {
	t.mu.Lock()
	t.routes = append(t.routes, info)
	t.mu.Unlock()
}

// Routes lista as rotas com nome registradas no ServeMux por todos os
// Routers e escopos, na ordem de registro, como Router::routes() no Cake.
// Rotas registradas direto no ServeMux, sem nome, ficam de fora.
func Routes(mux *http.ServeMux) []RouteInfo {
	table := tableFor(mux)
	table.mu.Lock()
	defer table.mu.Unlock()
	return append([]RouteInfo(nil), table.routes...)
}

// ErrNoRoute indica que nenhuma rota com nome atende a requisição.
var ErrNoRoute = errors.New("web: nenhuma rota com nome corresponde ao endereço")

// GenerateRoute usa a tabela do ServeMux para gerar uma URL por nome ou
// destino. Os valores posicionais preenchem os parâmetros ainda sem valor.
func GenerateRoute(mux *http.ServeMux, name string, destination Destination, options RouteURL, positional []string) (string, error) {
	routes := Routes(mux)
	for _, candidate := range routes {
		if name != "" && name != candidate.Name || name == "" && (destination == (Destination{}) || destination != candidate.Destination) {
			continue
		}
		params := make(map[string]string, len(options.Params)+len(positional))
		maps.Copy(params, options.Params)
		remaining := positional
		if len(candidate.pass) > 0 && (name == "" || len(positional) > 0) {
			if len(remaining) < len(candidate.pass) || !slices.Equal(remaining[:len(candidate.pass)], candidate.pass) {
				continue
			}
			remaining = remaining[len(candidate.pass):]
		}
		for _, segment := range candidate.segments {
			if segment.key != "" && params[segment.key] == "" && len(remaining) > 0 {
				params[segment.key] = remaining[0]
				remaining = remaining[1:]
			}
		}
		if len(remaining) > 0 {
			continue
		}
		last := candidate.segments[len(candidate.segments)-1].key
		group := &routeVariants{lastParam: last, routes: make(map[string]*configuredRoute)}
		for _, variant := range routes {
			if variant.Pattern == candidate.Pattern && variant.Extension != "" {
				group.routes[variant.Extension] = &configuredRoute{}
			}
		}
		route := configuredRoute{
			name: candidate.Name, host: candidate.Host, extension: candidate.Extension,
			segments: candidate.segments, patterns: candidate.patterns, group: group,
		}
		candidateOptions := options
		candidateOptions.Params = params
		target, err := route.url(candidateOptions)
		if err == nil {
			return target, nil
		}
	}
	return "", ErrNoRoute
}

// MatchRoute descobre a rota com nome que o ServeMux usaria para o método e
// o endereço, com os parâmetros de caminho, como "bin/cake routes check".
// O endereço pode ser um caminho ou uma URL absoluta, que define o host.
func MatchRoute(mux *http.ServeMux, method, target string) (RouteInfo, map[string]string, error) {
	u, err := url.Parse(target)
	if err != nil || !strings.HasPrefix(u.Path, "/") {
		return RouteInfo{}, nil, errors.New("web: endereço inválido " + target)
	}
	r := &http.Request{Method: method, URL: u, Host: u.Host, Header: http.Header{}}
	_, pattern := mux.Handler(r)
	if pattern == "" {
		return RouteInfo{}, nil, ErrNoRoute
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	// Variantes com extensão dividem o padrão do ServeMux e vêm antes, como
	// no despacho do Router.
	routes := Routes(mux)
	for _, withExtension := range []bool{true, false} {
		for _, route := range routes {
			if route.Pattern != pattern || (route.Extension != "") != withExtension {
				continue
			}
			if params, ok := route.match(parts); ok {
				return route, params, nil
			}
		}
	}
	return RouteInfo{}, nil, ErrNoRoute
}

func (route RouteInfo) match(parts []string) (map[string]string, bool) {
	if len(parts) != len(route.segments) {
		return nil, false
	}
	params := map[string]string{}
	for i, segment := range route.segments {
		value, err := url.PathUnescape(parts[i])
		if err != nil {
			return nil, false
		}
		if segment.key == "" {
			if i == len(parts)-1 && route.Extension != "" {
				value = strings.TrimSuffix(value, "."+route.Extension)
			}
			if escapeSegment(value) != segment.literal {
				return nil, false
			}
			continue
		}
		if i == len(parts)-1 {
			if route.Extension != "" {
				trimmed, ok := strings.CutSuffix(value, "."+route.Extension)
				if !ok || trimmed == "" {
					return nil, false
				}
				value = trimmed
			}
		}
		if pattern := route.patterns[segment.key]; pattern != nil && !pattern.MatchString(value) {
			return nil, false
		}
		params[segment.key] = value
	}
	return params, true
}
