package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// wantsJSON segue Controller::chooseViewClass() do CakePHP 5 com viewClasses()
// devolvendo apenas JsonView. O JSON vence quando o Accept cita application/json
// literalmente, salvo se o grupo de maior preferência não tem JSON e tem HTML.
// Sem Accept, com */* ou sem menção a JSON, a resposta é HTML.
func wantsJSON(r *http.Request) bool {
	groups := parseAccept(r.Header.Get("Accept"))
	for _, g := range groups {
		if slices.Contains(g, "application/json") {
			top := groups[0]
			prefersHTML := slices.Contains(top, "text/html") || slices.Contains(top, "application/xhtml+xml")
			return slices.Contains(top, "application/json") || !prefersHTML
		}
	}
	return false
}

// parseAccept agrupa os tipos por valor de q, do maior para o menor, como
// HeaderUtility::parseAccept() do Cake. Parâmetros que não são q são descartados.
// Diferença conhecida: o Cake mantém "1" e "1.0" em grupos separados; aqui também,
// mas os dois empatam na ordenação e ficam na ordem em que aparecem.
func parseAccept(header string) [][]string {
	type group struct {
		q     float64
		types []string
	}
	var groups []*group
	byQ := map[string]*group{}
	for _, item := range strings.Split(header, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		mediaType, q := item, "1.0"
		if i := strings.IndexByte(item, ';'); i >= 0 {
			mediaType = strings.TrimSpace(item[:i])
			for _, p := range strings.Split(item[i+1:], ";") {
				if j := strings.Index(p, "q="); j >= 0 {
					q = p[j+2:]
				}
			}
		}
		g := byQ[q]
		if g == nil {
			value, _ := strconv.ParseFloat(q, 64)
			g = &group{q: value}
			byQ[q] = g
			groups = append(groups, g)
		}
		// Como no PHP, q vazio ou "0" é falso: o tipo não entra (q=0 significa "não aceito").
		if q != "" && q != "0" {
			g.types = append(g.types, mediaType)
		}
	}
	slices.SortStableFunc(groups, func(a, b *group) int {
		switch {
		case a.q > b.q:
			return -1
		case a.q < b.q:
			return 1
		}
		return 0
	})
	out := make([][]string, len(groups))
	for i, g := range groups {
		out[i] = g.types
	}
	return out
}
