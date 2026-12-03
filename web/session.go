package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Session grava dados pequenos em um cookie assinado. O conteúdo é legível
// pelo cliente. Configure uma chave secreta e guarde dados privados no servidor.
type Session[T any] struct {
	Name   string
	Key    []byte
	MaxAge time.Duration
	Secure bool
}

// Write grava o valor e o instante atual. O leitor aplica MaxAge à assinatura.
func (s Session[T]) Write(w http.ResponseWriter, value T) error {
	if s.Name == "" || len(s.Key) == 0 {
		return errors.New("web: sessão sem nome ou chave")
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	payload := string(data) + "|" + strconv.FormatInt(time.Now().Unix(), 10)
	c := s.cookie()
	c.Value = base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + s.signature(s.Name+"\x00"+payload)
	if len(c.String()) > 4096 {
		return errors.New("web: cookie de sessão excede 4096 bytes")
	}
	if err := c.Valid(); err != nil {
		return err
	}
	http.SetCookie(w, c)
	return nil
}

// Read valida o cookie e decodifica o valor tipado.
func (s Session[T]) Read(r *http.Request) (T, bool) {
	return s.read(r, false)
}

func (s Session[T]) read(r *http.Request, legacySignature bool) (T, bool) {
	var zero T
	c, err := r.Cookie(s.Name)
	if err != nil || len(s.Key) == 0 || len(c.Value) > 4096 {
		return zero, false
	}
	encoded, signature, found := strings.Cut(c.Value, ".")
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if !found || err != nil {
		return zero, false
	}
	payload := string(raw)
	signed := hmac.Equal([]byte(signature), []byte(s.signature(s.Name+"\x00"+payload)))
	if !signed && (!legacySignature || !hmac.Equal([]byte(signature), []byte(s.signature(payload)))) {
		return zero, false
	}
	cut := strings.LastIndexByte(payload, '|')
	if cut < 0 {
		return zero, false
	}
	issued, err := strconv.ParseInt(payload[cut+1:], 10, 64)
	if err != nil {
		return zero, false
	}
	maxAge := s.MaxAge
	if maxAge == 0 {
		maxAge = 8 * time.Hour
	}
	age := time.Since(time.Unix(issued, 0))
	if age < 0 || age > maxAge {
		return zero, false
	}
	var value T
	if err := json.Unmarshal([]byte(payload[:cut]), &value); err != nil {
		return zero, false
	}
	return value, true
}

// Clear encerra a sessão no navegador.
func (s Session[T]) Clear(w http.ResponseWriter) {
	c := s.cookie()
	c.MaxAge = -1
	http.SetCookie(w, c)
}

func (s Session[T]) cookie() *http.Cookie {
	return &http.Cookie{Name: s.Name, Path: "/", HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteLaxMode}
}

func (s Session[T]) signature(payload string) string {
	mac := hmac.New(sha256.New, s.Key)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
