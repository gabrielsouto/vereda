package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/gabrielsouto/vereda/cache"
)

// CacheSessionStore adapta um backend de cache ao serviço de sessões. A
// configuração deve ser dedicada a sessões e pode ser compartilhada entre
// instâncias que usem o mesmo backend e namespace.
type CacheSessionStore[T any] struct {
	store     cache.Store
	namespace string
}

func NewCacheSessionStore[T any](store cache.Store, namespace string) (*CacheSessionStore[T], error) {
	if store == nil || namespace == "" {
		return nil, errors.New("web: sessão em cache exige backend e namespace")
	}
	return &CacheSessionStore[T]{store: store, namespace: namespace}, nil
}

func (s *CacheSessionStore[T]) key(id string) string {
	digest := sha256.Sum256([]byte(strconv.Quote(s.namespace) + "\x00" + id))
	return "session_" + hex.EncodeToString(digest[:])
}

func (s *CacheSessionStore[T]) Put(ctx context.Context, id string, value T, expires time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	key := s.key(id)
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("web: codificar sessão: %w", err)
	}
	ttl := time.Until(expires)
	if ttl <= 0 {
		return s.store.Delete(ctx, key)
	}
	return s.store.Set(ctx, key, data, ttl)
}

func (s *CacheSessionStore[T]) Get(ctx context.Context, id string) (T, bool, error) {
	var value T
	if err := ctx.Err(); err != nil {
		return value, false, err
	}
	data, ok, err := s.store.Get(ctx, s.key(id))
	if err != nil || !ok {
		return value, false, err
	}
	if err := json.Unmarshal(data, &value); err != nil {
		var zero T
		return zero, false, fmt.Errorf("web: decodificar sessão: %w", err)
	}
	return value, true, nil
}

func (s *CacheSessionStore[T]) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.store.Delete(ctx, s.key(id))
}

// Move delega a troca de identificador ao backend, sem regravar o prazo.
func (s *CacheSessionStore[T]) Move(ctx context.Context, from, to string) (bool, error) {
	backend, ok := s.store.(SessionMover)
	if !ok {
		return false, errors.New("web: cache de sessões sem renovação")
	}
	return backend.Move(ctx, s.key(from), s.key(to))
}
