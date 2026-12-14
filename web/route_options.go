package web

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Destination identifica a action para gerar URLs sem conhecer o nome da rota.
type Destination struct {
	Prefix     string
	Controller string
	Action     string
}

// RouteOptions declara as condições de uma variante.
// Host recebe um nome de domínio sem porta. Extension recebe o sufixo sem ponto.
// Patterns associa parâmetros de caminho a expressões regulares que casam o valor inteiro.
type RouteOptions struct {
	Destination Destination
	// Pass contém argumentos fixos do destino, como "home" em Pages.display.
	// A geração por destino os consome antes dos parâmetros do caminho.
	Pass      []string
	Host      string
	Extension string
	Patterns  map[string]string
}

type configuredRoute struct {
	name      string
	host      string
	extension string
	segments  []routeSegment
	patterns  map[string]*regexp.Regexp
	handler   http.Handler
	group     *routeVariants
}

type routeVariants struct {
	lastParam string
	routes    map[string]*configuredRoute
}

var routeExtension = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

// HandleRoute registra condições usadas tanto no despacho quanto na geração da URL.
// Variantes de um mesmo parâmetro final podem atender extensões diferentes.
func (r *Router) HandleRoute(name, pattern string, options RouteOptions, h http.Handler) {
	if strings.TrimSpace(name) == "" || h == nil {
		panic("web: rota exige nome e handler")
	}
	if _, exists := r.named[name]; exists {
		panic(fmt.Sprintf("web: nome de rota duplicado %q", name))
	}
	segments, err := namedSegments(pattern)
	if err != nil {
		panic(err)
	}
	if r.basePath != "" {
		pattern = r.atBase(pattern)
		base, err := namedSegments(r.basePath)
		if err != nil {
			panic(err)
		}
		segments = append(base, segments...)
	}
	host := strings.ToLower(options.Host)
	if host != "" && (!validRouteAuthority(host) || strings.Contains(host, ":")) {
		panic(fmt.Sprintf("web: host de rota inválido %q", host))
	}
	if options.Extension != "" && !routeExtension.MatchString(options.Extension) {
		panic(fmt.Sprintf("web: extensão de rota inválida %q", options.Extension))
	}
	destination := options.Destination
	if destination != (Destination{}) && (destination.Controller == "" || destination.Action == "") {
		panic("web: destino exige controller e action")
	}
	patterns := make(map[string]*regexp.Regexp, len(options.Patterns))
	for _, segment := range segments {
		if raw, ok := options.Patterns[segment.key]; ok && segment.key != "" {
			patterns[segment.key], err = regexp.Compile(`\A(?:` + raw + `)\z`)
			if err != nil {
				panic(fmt.Errorf("web: expressão do parâmetro %q: %w", segment.key, err))
			}
		}
	}
	if len(patterns) != len(options.Patterns) {
		panic("web: restrição de parâmetro desconhecido")
	}
	last := segments[len(segments)-1]
	if options.Extension != "" && last == (routeSegment{}) {
		panic("web: extensão exige um segmento final")
	}
	route := &configuredRoute{
		name: name, host: host, extension: options.Extension, segments: segments, patterns: patterns, handler: h,
	}
	parts := strings.Fields(pattern)
	i := len(parts) - 1
	parts[i] = host + parts[i]
	key := options.Extension
	if last.key == "" {
		if options.Extension != "" {
			parts[i] += "." + options.Extension
		}
		key = ""
	}
	muxPattern := strings.Join(parts, " ")
	group := r.variants[muxPattern]
	if group == nil {
		group = &routeVariants{lastParam: last.key, routes: make(map[string]*configuredRoute)}
		r.mux.Handle(muxPattern, group)
		r.variants[muxPattern] = group
	}
	if group.routes[key] != nil {
		panic(fmt.Sprintf("web: variante de rota duplicada %q", muxPattern))
	}
	group.routes[key] = route
	route.group = group
	r.named[name] = route
	method, path := "", parts[i]
	if len(parts) == 2 {
		method = parts[0]
	}
	path = strings.TrimSuffix(strings.TrimPrefix(path, host), "{$}")
	if options.Extension != "" && last.key != "" {
		path += "." + options.Extension
	}
	tableFor(r.mux).add(RouteInfo{
		Name: name, Method: method, Path: path, Host: host, Extension: options.Extension,
		Destination: destination, Pattern: muxPattern, segments: segments, patterns: patterns, pass: slices.Clone(options.Pass),
	})
	if destination != (Destination{}) {
		r.destinations[destination] = append(r.destinations[destination], route)
	}
}

func (g *routeVariants) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := g.routes[""]
	if g.lastParam != "" {
		raw := r.PathValue(g.lastParam)
		if value, variant := g.withExtension(raw); variant != nil {
			route = variant
			r.SetPathValue(g.lastParam, value)
			defer r.SetPathValue(g.lastParam, raw)
		}
	}
	if route != nil {
		for field, pattern := range route.patterns {
			if !pattern.MatchString(r.PathValue(field)) {
				http.NotFound(w, r)
				return
			}
		}
		route.handler.ServeHTTP(w, r)
		return
	}
	http.NotFound(w, r)
}

func (g *routeVariants) withExtension(value string) (string, *configuredRoute) {
	dot := strings.LastIndexByte(value, '.')
	if dot <= 0 || dot == len(value)-1 {
		return "", nil
	}
	return value[:dot], g.routes[value[dot+1:]]
}

// RouteURL reúne os valores de caminho, query e autoridade da URL.
// Scheme vazio gera um caminho relativo à origem. Para URLs absolutas,
// Host pode incluir uma porta e deve ser compatível com a rota.
type RouteURL struct {
	Params    map[string]string
	Query     url.Values
	Host      string
	Scheme    string
	Extension string
}

// URLForName gera a URL para um nome completo, incluindo prefixos de escopo.
func (r *Router) URLForName(name string, options RouteURL) (string, error) {
	route, ok := r.named[name]
	if !ok {
		return "", fmt.Errorf("web: rota %q não encontrada", name)
	}
	return route.url(options)
}

// URLForDestination gera a URL quando uma única variante aceita as opções.
func (r *Router) URLForDestination(destination Destination, options RouteURL) (string, error) {
	var found string
	for _, route := range r.destinations[destination] {
		target, err := route.url(options)
		if err != nil {
			continue
		}
		if found != "" {
			return "", fmt.Errorf("web: mais de uma variante para %s.%s", destination.Controller, destination.Action)
		}
		found = target
	}
	if found == "" {
		return "", fmt.Errorf("web: nenhuma variante aceita as opções para %s.%s", destination.Controller, destination.Action)
	}
	return found, nil
}

func (route *configuredRoute) url(options RouteURL) (string, error) {
	if options.Extension != "" && options.Extension != route.extension {
		return "", fmt.Errorf("web: extensão %q incompatível com a rota %q", options.Extension, route.name)
	}
	host := options.Host
	if host == "" {
		host = route.host
	}
	if host != "" {
		if !validRouteAuthority(host) {
			return "", fmt.Errorf("web: autoridade de URL inválida %q", host)
		}
		authority := url.URL{Host: host}
		if route.host != "" && !strings.EqualFold(authority.Hostname(), route.host) {
			return "", fmt.Errorf("web: host %q incompatível com a rota %q", host, route.name)
		}
	}
	path, err := route.path(options.Params)
	if err != nil {
		return "", err
	}
	if route.extension == "" && route.group.lastParam != "" {
		if _, variant := route.group.withExtension(options.Params[route.group.lastParam]); variant != nil {
			return "", fmt.Errorf("web: valor final reservado por outra variante da rota %q", route.name)
		}
	}
	if query := options.Query.Encode(); query != "" {
		path += "?" + query
	}
	if options.Scheme == "" {
		return path, nil
	}
	if host == "" || (options.Scheme != "http" && options.Scheme != "https") {
		return "", fmt.Errorf("web: URL absoluta exige esquema HTTP(S) e host")
	}
	return options.Scheme + "://" + strings.ToLower(host) + path, nil
}

func validRouteAuthority(host string) bool {
	if strings.ContainsAny(host, "/\\?#@%") {
		return false
	}
	parsed, err := url.Parse("http://" + host)
	return err == nil && parsed.Hostname() != "" && !strings.HasSuffix(host, ":")
}
