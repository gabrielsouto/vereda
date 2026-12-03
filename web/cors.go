package web

import (
	"net/http"
	"slices"
	"strings"
)

// CORS controla o acesso ao escopo a partir das origens configuradas.
// Origens são comparadas integralmente. Métodos devem estar em maiúsculas.
type CORS struct {
	Origins []string
	Methods []string
	Headers []string
}

func (c CORS) Middleware(next http.Handler) http.Handler {
	origins, methods, headers := slices.Clone(c.Origins), slices.Clone(c.Methods), slices.Clone(c.Headers)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		requestedMethod := r.Header.Get("Access-Control-Request-Method")
		preflight := r.Method == http.MethodOptions && requestedMethod != ""
		if preflight {
			w.Header().Add("Vary", "Access-Control-Request-Method")
			w.Header().Add("Vary", "Access-Control-Request-Headers")
		}
		if origin == "" && !preflight {
			next.ServeHTTP(w, r)
			return
		}
		method := r.Method
		if preflight {
			method = requestedMethod
		}
		requestedHeaders := strings.Join(r.Header.Values("Access-Control-Request-Headers"), ",")
		if origin == "" || len(r.Header.Values("Origin")) != 1 || !slices.Contains(origins, origin) || !slices.Contains(methods, method) ||
			(preflight && !allowedCORSHeaders(requestedHeaders, headers)) {
			http.Error(w, "Origem ou preflight não permitido", http.StatusForbidden)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		if preflight {
			w.Header().Set("Access-Control-Allow-Methods", strings.Join(methods, ", "))
			if len(headers) > 0 {
				w.Header().Set("Access-Control-Allow-Headers", strings.Join(headers, ", "))
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func allowedCORSHeaders(requested string, allowed []string) bool {
	if strings.TrimSpace(requested) == "" {
		return true
	}
	for _, item := range strings.Split(requested, ",") {
		item = strings.TrimSpace(item)
		if item == "" || !slices.ContainsFunc(allowed, func(header string) bool { return strings.EqualFold(item, header) }) {
			return false
		}
	}
	return true
}
