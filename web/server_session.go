package web

import (
	"github.com/gabrielsouto/vereda/telemetry"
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

// SessionPurger é o contrato opcional para coletar sessões já vencidas.
type SessionPurger interface {
	Purge(context.Context, time.Time) (int64, error)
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

func (s *MemorySessionStore[T]) Move(ctx context.Context, from, to string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, found := s.records[from]
	if !found || !time.Now().Before(record.expires) {
		return false, nil
	}
	delete(s.records, from)
	s.records[to] = record
	return true, nil
}

// SessionMover é o contrato opcional para a renovação. Move transfere uma
// sessão ativa ao novo identificador em uma operação indivisível, preservando
// o valor e seu vencimento. O destino é um identificador novo da aplicação.
type SessionMover interface {
	Move(ctx context.Context, from, to string) (bool, error)
}

// SessionCookieOptions controla o cookie que transporta o ID da sessão.
// O padrão usa caminho /, HttpOnly, SameSite=Lax e vida da janela do navegador.
type SessionCookieOptions struct {
	Path        string
	Domain      string
	HTTPOnly    *bool
	SameSite    http.SameSite
	Lifetime    time.Duration
	Partitioned bool
}

// ServerSession envia só um identificador aleatório no cookie. MaxAge é uma
// validade absoluta a partir do login e assume oito horas quando omitida.
type ServerSession[T any] struct {
	Name   string
	Store  SessionStore[T]
	MaxAge time.Duration
	Secure bool
	Cookie SessionCookieOptions
}

type sessionContextKey[T any] struct{}

// Middleware disponibiliza o serviço à aplicação sem abrir uma sessão
// até que uma action chame Read, Write, Renew ou Clear.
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

func (s ServerSession[T]) Write(w http.ResponseWriter, r *http.Request, value T) (err error) {
	finish := telemetry.Begin(r.Context(), telemetry.SessionWrite)
	defer func() { finish(telemetry.Result(err)) }()
	if s.Store == nil {
		return errors.New("web: configuração de sessão no servidor inválida")
	}
	if err := s.ValidateCookie(); err != nil {
		return err
	}
	maxAge := s.MaxAge
	if maxAge == 0 {
		maxAge = 8 * time.Hour
	}
	ctx := r.Context()
	next := rand.Text()
	cookie := s.cookie()
	cookie.Value = next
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

// Renew troca apenas o identificador de uma sessão ativa. O valor e o prazo
// de expiração no servidor são preservados. Sem sessão, retorna false.
func (s ServerSession[T]) Renew(w http.ResponseWriter, r *http.Request) (renewed bool, err error) {
	finish := telemetry.Begin(r.Context(), telemetry.SessionRenew)
	defer func() { finish(telemetry.Lookup(renewed, err)) }()
	old := s.id(r)
	if old == "" {
		return false, nil
	}
	if err := s.ValidateCookie(); err != nil {
		return false, err
	}
	store, ok := s.Store.(SessionMover)
	if !ok {
		return false, errors.New("web: armazenamento de sessão sem renovação")
	}
	next := rand.Text()
	done, err := store.Move(r.Context(), old, next)
	if err != nil || !done {
		return false, err
	}
	cookie := s.cookie()
	cookie.Value = next
	http.SetCookie(w, cookie)
	return true, nil
}

func (s ServerSession[T]) Read(r *http.Request) (value T, found bool, err error) {
	finish := telemetry.Begin(r.Context(), telemetry.SessionRead)
	defer func() { finish(telemetry.Lookup(found, err)) }()
	if key := s.id(r); key != "" && s.Store != nil {
		return s.Store.Get(r.Context(), key)
	}
	var zero T
	return zero, false, nil
}

// FormBinding vincula FormProtection a uma sessão de servidor ativa.
func (s ServerSession[T]) FormBinding(r *http.Request) (string, error) {
	_, found, err := s.Read(r)
	if err != nil || !found {
		return "", err
	}
	return s.id(r), nil
}

// Clear revoga a sessão antes de apagar a referência no navegador.
func (s ServerSession[T]) Clear(w http.ResponseWriter, r *http.Request) (err error) {
	finish := telemetry.Begin(r.Context(), telemetry.SessionClear)
	defer func() { finish(telemetry.Result(err)) }()
	if err := s.ValidateCookie(); err != nil {
		return err
	}
	if key := s.id(r); key != "" && s.Store != nil {
		if err := s.Store.Delete(r.Context(), key); err != nil {
			return err
		}
	}
	cookie := s.cookie()
	cookie.MaxAge = -1
	cookie.Expires = time.Unix(0, 0).UTC()
	http.SetCookie(w, cookie)
	return nil
}

// ValidateCookie verifica as opções sem acessar o armazenamento.
func (s ServerSession[T]) ValidateCookie() error {
	o := s.Cookie
	if s.MaxAge < 0 || o.Lifetime < 0 || o.Lifetime%time.Second != 0 ||
		int64(int(o.Lifetime/time.Second)) != int64(o.Lifetime/time.Second) ||
		(o.Path != "" && o.Path[0] != '/') || o.SameSite < 0 || o.SameSite > http.SameSiteNoneMode {
		return errors.New("web: opções de cookie da sessão inválidas")
	}
	if o.SameSite == http.SameSiteNoneMode && !s.Secure {
		return errors.New("web: cookie de sessão SameSite=None exige Secure")
	}
	return s.cookie().Valid()
}

func (s ServerSession[T]) cookie() *http.Cookie {
	c := (Session[T]{Name: s.Name, Secure: s.Secure}).cookie()
	o := s.Cookie
	if o.Path != "" {
		c.Path = o.Path
	}
	c.Domain = o.Domain
	c.Partitioned = o.Partitioned
	if o.HTTPOnly != nil {
		c.HttpOnly = *o.HTTPOnly
	}
	if o.SameSite != 0 {
		c.SameSite = o.SameSite
	}
	if o.Lifetime > 0 {
		c.MaxAge = int(o.Lifetime / time.Second)
		c.Expires = time.Now().Add(o.Lifetime)
	}
	return c
}

func (s ServerSession[T]) id(r *http.Request) string {
	cookie, err := r.Cookie(s.Name)
	if err != nil || len(cookie.Value) > 128 {
		return ""
	}
	return cookie.Value
}
