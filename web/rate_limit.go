package web

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type rateWindow struct {
	used int
	end  time.Time
}

// RateLimiter aplica uma cota por chave em uma janela iniciada no primeiro pedido.
// Reutilize a instância nas rotas que compartilham a mesma cota.
type RateLimiter struct {
	limit       int
	window      time.Duration
	key         func(*http.Request) string
	now         func() time.Time
	mu          sync.Mutex
	windows     map[string]rateWindow
	nextCleanup time.Time
}

// NewRateLimiter usa o endereço remoto como chave quando key é nil.
func NewRateLimiter(limit int, window time.Duration, key func(*http.Request) string) *RateLimiter {
	if limit <= 0 || window <= 0 {
		panic("web: cota ou janela inválida")
	}
	if key == nil {
		key = remoteHost
	}
	return &RateLimiter{limit: limit, window: window, key: key, now: time.Now, windows: make(map[string]rateWindow)}
}

func (l *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wait := l.take(l.key(r)); wait > 0 {
			seconds := 1 + int64((wait-1)/time.Second)
			w.Header().Set("Retry-After", strconv.FormatInt(seconds, 10))
			http.Error(w, "Limite de requisições excedido", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (l *RateLimiter) take(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !now.Before(l.nextCleanup) {
		for key, entry := range l.windows {
			if !now.Before(entry.end) {
				delete(l.windows, key)
			}
		}
		l.nextCleanup = now.Add(l.window)
	}
	entry := l.windows[key]
	if !now.Before(entry.end) {
		entry = rateWindow{end: now.Add(l.window)}
	}
	if entry.used == l.limit {
		return entry.end.Sub(now)
	}
	entry.used++
	l.windows[key] = entry
	return 0
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
