// Package lock coordena trabalho exclusivo por nome, como o Cake\Lock do
// CakePHP 5.4. Cada aquisição recebe um token aleatório e um prazo. Só quem
// tem o token libera ou renova o lock, e um lock vencido pode ser adquirido
// por outro processo; o titular anterior descobre a perda ao renovar e não
// consegue liberar a nova aquisição.
package lock

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Engine é o backend. Acquire devolve nil, sem erro, quando outro titular
// tem o lock. Release e Refresh devolvem false quando o token não é mais o
// titular, inclusive depois da expiração.
type Engine interface {
	Acquire(ctx context.Context, resource, token string, ttl time.Duration) (bool, error)
	Release(ctx context.Context, resource, token string) (bool, error)
	Refresh(ctx context.Context, resource, token string, ttl time.Duration) (bool, error)
	IsLocked(ctx context.Context, resource string) (bool, error)
	ForceRelease(ctx context.Context, resource string) error
}

// Locker aplica prefixo, prazo padrão e espera sobre um Engine, como uma
// configuração de Lock::setConfig().
type Locker struct {
	Engine Engine
	// Prefix separa aplicações que dividem o mesmo backend.
	Prefix string
	// TTL é o prazo quando a chamada não informa outro; o padrão é 5 minutos.
	TTL time.Duration
	// Retry é o intervalo entre tentativas de AcquireWait; o padrão é 100 ms.
	Retry time.Duration
}

// Acquired é um lock obtido, como o AcquiredLock do Cake.
type Acquired struct {
	Resource   string
	Token      string
	TTL        time.Duration
	AcquiredAt time.Time

	locker   *Locker
	released bool
}

// ErrInvalidResource indica nome vazio ou longo demais.
var ErrInvalidResource = errors.New("lock: recurso inválido")

func (l *Locker) key(resource string) (string, error) {
	if l == nil || l.Engine == nil {
		return "", errors.New("lock: configuração sem backend")
	}
	key := l.Prefix + strings.Join(strings.Fields(resource), "_")
	if strings.TrimSpace(resource) == "" || len(key) > 190 {
		return "", fmt.Errorf("%w: %q", ErrInvalidResource, resource)
	}
	return key, nil
}

func (l *Locker) ttl(ttl time.Duration) time.Duration {
	switch {
	case ttl > 0:
		return ttl
	case l.TTL > 0:
		return l.TTL
	}
	return 5 * time.Minute
}

// Acquire tenta uma vez. Devolve nil quando o recurso está com outro titular.
func (l *Locker) Acquire(ctx context.Context, resource string, ttl time.Duration) (*Acquired, error) {
	key, err := l.key(resource)
	if err != nil {
		return nil, err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(raw)
	ttl = l.ttl(ttl)
	ok, err := l.Engine.Acquire(ctx, key, token, ttl)
	if err != nil || !ok {
		return nil, err
	}
	return &Acquired{Resource: resource, Token: token, TTL: ttl, AcquiredAt: time.Now(), locker: l}, nil
}

// AcquireWait tenta até conseguir ou até timeout, como Lock::acquireBlocking.
// Devolve nil quando o prazo de espera acaba sem aquisição.
func (l *Locker) AcquireWait(ctx context.Context, resource string, ttl, timeout time.Duration) (*Acquired, error) {
	retry := l.Retry
	if retry <= 0 {
		retry = 100 * time.Millisecond
	}
	deadline := time.Now().Add(timeout)
	for {
		acquired, err := l.Acquire(ctx, resource, ttl)
		if err != nil || acquired != nil {
			return acquired, err
		}
		wait := min(retry, time.Until(deadline))
		if wait <= 0 {
			return nil, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// Synchronized executa work com o lock e o libera no fim, como
// Lock::synchronized. ran é false quando a espera terminou sem o lock.
func (l *Locker) Synchronized(ctx context.Context, resource string, ttl, timeout time.Duration, work func(context.Context) error) (ran bool, err error) {
	acquired, err := l.AcquireWait(ctx, resource, ttl, timeout)
	if err != nil || acquired == nil {
		return false, err
	}
	defer func() {
		if _, releaseErr := acquired.Release(context.WithoutCancel(ctx)); err == nil {
			err = releaseErr
		}
	}()
	return true, work(ctx)
}

// IsLocked informa se o recurso tem um titular dentro do prazo.
func (l *Locker) IsLocked(ctx context.Context, resource string) (bool, error) {
	key, err := l.key(resource)
	if err != nil {
		return false, err
	}
	return l.Engine.IsLocked(ctx, key)
}

// ForceRelease remove o lock de qualquer titular. É uma operação
// administrativa, como Lock::forceRelease.
func (l *Locker) ForceRelease(ctx context.Context, resource string) error {
	key, err := l.key(resource)
	if err != nil {
		return err
	}
	return l.Engine.ForceRelease(ctx, key)
}

// Release libera o lock se o token ainda for o titular. Devolve false depois
// de uma liberação anterior, da expiração ou de outra aquisição.
func (a *Acquired) Release(ctx context.Context) (bool, error) {
	if a == nil || a.released || a.locker == nil {
		return false, nil
	}
	key, err := a.locker.key(a.Resource)
	if err != nil {
		return false, err
	}
	ok, err := a.locker.Engine.Release(ctx, key, a.Token)
	if ok && err == nil {
		a.released = true
	}
	return ok, err
}

// Refresh renova o prazo. Devolve false quando o lock já foi perdido: o
// titular deve conferir isso antes de cada etapa do trabalho protegido.
func (a *Acquired) Refresh(ctx context.Context, ttl time.Duration) (bool, error) {
	if a == nil || a.released || a.locker == nil {
		return false, nil
	}
	key, err := a.locker.key(a.Resource)
	if err != nil {
		return false, err
	}
	ttl = a.locker.ttl(ttl)
	ok, err := a.locker.Engine.Refresh(ctx, key, a.Token, ttl)
	if ok && err == nil {
		a.TTL, a.AcquiredAt = ttl, time.Now()
	}
	return ok, err
}

// Claim reconstrói um lock a partir do token, para liberar ou renovar em
// outro processo. Sem o token certo, as operações devolvem false.
func (l *Locker) Claim(resource, token string) *Acquired {
	return &Acquired{Resource: resource, Token: token, locker: l}
}
