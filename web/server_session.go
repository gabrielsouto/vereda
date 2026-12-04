package web

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"sync"
	"time"
)

// SessionStore mantém o conteúdo das sessões no servidor e aplica a expiração.
type SessionStore[T any] interface {
	Put(context.Context, string, T, time.Time) error
	Get(context.Context, string) (T, bool, error)
	Delete(context.Context, string) error
}

type sessionRecord[T any] struct {
	value   T
	expires time.Time
}

// MemorySessionStore mantém sessões por processo. O valor zero está pronto para uso.
type MemorySessionStore[T any] struct {
	mu          sync.Mutex
	records     map[string]sessionRecord[T]
	nextCleanup time.Time
}

func (s *MemorySessionStore[T]) Put(_ context.Context, key string, value T, expires time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.records == nil {
		s.records = make(map[string]sessionRecord[T])
	}
	if !now.Before(s.nextCleanup) {
		for id, record := range s.records {
			if !now.Before(record.expires) {
				delete(s.records, id)
			}
		}
		s.nextCleanup = now.Add(time.Minute)
	}
	s.records[key] = sessionRecord[T]{value: value, expires: expires}
	return nil
}

func (s *MemorySessionStore[T]) Get(_ context.Context, key string) (T, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if record, ok := s.records[key]; ok && time.Now().Before(record.expires) {
		return record.value, true, nil
	}
	delete(s.records, key)
	var zero T
	return zero, false, nil
}

func (s *MemorySessionStore[T]) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.records, key)
	return nil
}

// ServerSession envia só um identificador aleatório no cookie. MaxAge é uma
// validade absoluta a partir do login e assume oito horas quando omitida.
type ServerSession[T any] struct {
	Name   string
	Store  SessionStore[T]
	MaxAge time.Duration
	Secure bool
}

type sessionContextKey[T any] struct{}

// Middleware disponibiliza o serviço à aplicação sem abrir uma sessão
// até que uma action chame Read, Write ou Clear.
func (s ServerSession[T]) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), sessionContextKey[T]{}, s)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestSession devolve o serviço registrado com o mesmo tipo de valor.
func RequestSession[T any](r *http.Request) (ServerSession[T], bool) {
	s, ok := r.Context().Value(sessionContextKey[T]{}).(ServerSession[T])
	return s, ok
}

func (s ServerSession[T]) Write(w http.ResponseWriter, r *http.Request, value T) error {
	if s.Name == "" || s.Store == nil || s.MaxAge < 0 {
		return errors.New("web: configuração de sessão no servidor inválida")
	}
	maxAge := s.MaxAge
	if maxAge == 0 {
		maxAge = 8 * time.Hour
	}
	ctx := r.Context()
	next := rand.Text()
	cookie := s.cookie()
	cookie.Value = next
	if err := cookie.Valid(); err != nil {
		return err
	}
	if err := s.Store.Put(ctx, next, value, time.Now().Add(maxAge)); err != nil {
		return err
	}
	if old := s.id(r); old != "" {
		if err := s.Store.Delete(ctx, old); err != nil {
			return errors.Join(err, s.Store.Delete(ctx, next))
		}
	}
	http.SetCookie(w, cookie)
	return nil
}

func (s ServerSession[T]) Read(r *http.Request) (T, bool, error) {
	if key := s.id(r); key != "" && s.Store != nil {
		return s.Store.Get(r.Context(), key)
	}
	var zero T
	return zero, false, nil
}

// Clear revoga a sessão antes de apagar a referência no navegador.
func (s ServerSession[T]) Clear(w http.ResponseWriter, r *http.Request) error {
	if key := s.id(r); key != "" && s.Store != nil {
		if err := s.Store.Delete(r.Context(), key); err != nil {
			return err
		}
	}
	cookie := s.cookie()
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
	return nil
}

func (s ServerSession[T]) cookie() *http.Cookie {
	return (Session[T]{Name: s.Name, Secure: s.Secure}).cookie()
}

func (s ServerSession[T]) id(r *http.Request) string {
	cookie, err := r.Cookie(s.Name)
	if err != nil || len(cookie.Value) > 128 {
		return ""
	}
	return cookie.Value
}
