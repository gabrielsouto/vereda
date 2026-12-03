package web

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

// SecurityHeaders configura políticas de resposta para um conjunto de rotas.
type SecurityHeaders struct {
	NoSniff        bool
	FrameOptions   string
	ReferrerPolicy string
	CSP            string
	CSPReportOnly  bool
}

func (policy SecurityHeaders) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		if policy.NoSniff {
			headers.Set("X-Content-Type-Options", "nosniff")
		}
		if policy.FrameOptions != "" {
			headers.Set("X-Frame-Options", policy.FrameOptions)
		}
		if policy.ReferrerPolicy != "" {
			headers.Set("Referrer-Policy", policy.ReferrerPolicy)
		}
		if policy.CSP != "" {
			name := "Content-Security-Policy"
			if policy.CSPReportOnly {
				name = "Content-Security-Policy-Report-Only"
			}
			headers.Set(name, policy.CSP)
		}
		next.ServeHTTP(w, r)
	})
}

// HTTPS redireciona GET ao host canônico e exige conexão segura para outros
// métodos. HSTS é emitido só em TLS ou quando um proxy configurado confirma HTTPS.
type HTTPS struct {
	Host           string
	Status         int
	HSTS           string
	TrustedProxies []netip.Prefix
}

func (policy HTTPS) Middleware(next http.Handler) http.Handler {
	if !validRouteAuthority(policy.Host) || strings.TrimSpace(policy.Host) != policy.Host {
		panic("web: host canônico de HTTPS inválido")
	}
	switch policy.Status {
	case 0:
		policy.Status = http.StatusPermanentRedirect
	case http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		panic("web: status de redirecionamento HTTPS inválido")
	}
	policy.TrustedProxies = slices.Clone(policy.TrustedProxies)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if policy.isSecure(r) {
			if policy.HSTS != "" {
				w.Header().Set("Strict-Transport-Security", policy.HSTS)
			}
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet {
			err := HTTPError{Status: http.StatusBadRequest, Message: "Use HTTPS"}
			page := describeError(err)
			reportHTTPError(w, page.Status, err)
			if wantsJSON(r) {
				writeJSONFailure(w, page)
			} else {
				errorHeaders(w)
				http.Error(w, page.Message, page.Status)
			}
			return
		}
		target := url.URL{
			Scheme: "https", Host: policy.Host, Path: r.URL.Path, RawPath: r.URL.RawPath,
			RawQuery: r.URL.RawQuery, ForceQuery: r.URL.ForceQuery,
		}
		http.Redirect(w, r, target.String(), policy.Status)
	})
}

func (policy HTTPS) isSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	proto := r.Header.Values("X-Forwarded-Proto")
	if len(proto) != 1 || !strings.EqualFold(strings.TrimSpace(proto[0]), "https") {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(policy.TrustedProxies, func(prefix netip.Prefix) bool {
		return prefix.Contains(address.Unmap())
	})
}
