// Package cache guarda resultados com prazo de validade em configurações
// nomeadas, como o Cache do CakePHP. Cada Cache combina um backend (Store),
// um prefixo, a duração e os grupos que permitem invalidar várias chaves de
// uma vez. Os valores são serializados com encoding/gob, o papel do
// serialize() do PHP: campos exportados sobrevivem mesmo com json:"-".
package cache

import (
	"github.com/gabrielsouto/vereda/telemetry"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Store é o backend. Get devolve false para chave ausente ou expirada.
// ttl zero grava sem expiração.
type Store interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
	// Clear remove as chaves com o prefixo informado.
	Clear(ctx context.Context, prefix string) error
}

// Cache é uma configuração nomeada, como Cache::setConfig('catalog', [...]).
type Cache struct {
	Name  string
	Store Store
	// Prefix separa configurações que dividem o mesmo backend.
	Prefix string
	// Duration é o prazo de cada gravação; zero não expira.
	Duration time.Duration
	// Groups são invalidados juntos por ClearGroup.
	Groups []string
}

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,180}$`)

func checkKey(key string) error {
	if !keyPattern.MatchString(key) {
		return fmt.Errorf("cache: chave inválida %q", key)
	}
	return nil
}

func (c *Cache) check(key string) error {
	if c == nil || c.Store == nil {
		return errors.New("cache: configuração sem backend")
	}
	if c.Prefix != "" {
		if err := checkKey(c.Prefix); err != nil {
			return err
		}
	}
	return checkKey(key)
}

// Os grupos são versões guardadas no próprio backend: invalidar um grupo grava
// uma versão nova e as chaves antigas deixam de ser encontradas, sem varrer o
// backend. Sem versão gravada, o grupo está na versão "0". Por isso dois
// processos que compartilham o backend enxergam a mesma invalidação.
func (c *Cache) groupKey(group string) string { return c.Prefix + "group_" + group }

func (c *Cache) key(ctx context.Context, key string) (string, error) {
	if err := c.check(key); err != nil {
		return "", err
	}
	full := c.Prefix
	for _, group := range c.Groups {
		version, found, err := c.Store.Get(ctx, c.groupKey(group))
		if err != nil {
			return "", err
		}
		if !found {
			version = []byte("0")
		}
		full += group + "-" + string(version) + "_"
	}
	return full + key, nil
}

// Read decodifica em dst o valor guardado em key e informa se ele existia.
func (c *Cache) Read(ctx context.Context, key string, dst any) (found bool, err error) {
	finish := telemetry.Begin(ctx, telemetry.CacheRead)
	defer func() { finish(telemetry.Lookup(found, err)) }()
	full, err := c.key(ctx, key)
	if err != nil {
		return false, err
	}
	raw, found, err := c.Store.Get(ctx, full)
	if err == nil && found {
		err = gob.NewDecoder(bytes.NewReader(raw)).Decode(dst)
		if err != nil && counterValue(raw, dst) {
			err = nil // contador gravado por Increment, em texto decimal
		}
		if err != nil {
			err = fmt.Errorf("cache: %s/%s: %w", c.Name, key, err)
		}
	}
	record(ctx, c.Name, key, found && err == nil)
	return found && err == nil, err
}

// Write grava value com a duração da configuração.
func (c *Cache) Write(ctx context.Context, key string, value any) (err error) {
	finish := telemetry.Begin(ctx, telemetry.CacheWrite)
	defer func() { finish(telemetry.Result(err)) }()
	full, err := c.key(ctx, key)
	if err != nil {
		return err
	}
	raw, err := encode(value)
	if err != nil {
		return fmt.Errorf("cache: %s/%s: %w", c.Name, key, err)
	}
	return c.Store.Set(ctx, full, raw, c.Duration)
}

// encode grava inteiros em texto decimal, como os engines do Cake fazem com
// is_int(), para que Increment e Decrement operem sobre valores escritos por
// Write. Os demais valores usam gob.
func encode(value any) ([]byte, error) {
	switch n := value.(type) {
	case int:
		return []byte(strconv.FormatInt(int64(n), 10)), nil
	case int8:
		return []byte(strconv.FormatInt(int64(n), 10)), nil
	case int16:
		return []byte(strconv.FormatInt(int64(n), 10)), nil
	case int32:
		return []byte(strconv.FormatInt(int64(n), 10)), nil
	case int64:
		return []byte(strconv.FormatInt(n, 10)), nil
	}
	var buf bytes.Buffer
	err := gob.NewEncoder(&buf).Encode(value)
	return buf.Bytes(), err
}

// Delete remove key.
func (c *Cache) Delete(ctx context.Context, key string) (err error) {
	finish := telemetry.Begin(ctx, telemetry.CacheDelete)
	defer func() { finish(telemetry.Result(err)) }()
	full, err := c.key(ctx, key)
	if err != nil {
		return err
	}
	return c.Store.Delete(ctx, full)
}

// ClearGroup invalida todas as chaves gravadas sob group nesta configuração.
func (c *Cache) ClearGroup(ctx context.Context, group string) (err error) {
	finish := telemetry.Begin(ctx, telemetry.CacheClear)
	defer func() { finish(telemetry.Result(err)) }()
	if err := c.check(group); err != nil {
		return err
	}
	declared := false
	for _, g := range c.Groups {
		declared = declared || g == group
	}
	if !declared {
		return fmt.Errorf("cache: a configuração %s não declara o grupo %q", c.Name, group)
	}
	token := make([]byte, 8)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	return c.Store.Set(ctx, c.groupKey(group), []byte(hex.EncodeToString(token)), 0)
}

// Clear remove todas as chaves da configuração, inclusive versões de grupos.
func (c *Cache) Clear(ctx context.Context) (err error) {
	finish := telemetry.Begin(ctx, telemetry.CacheClear)
	defer func() { finish(telemetry.Result(err)) }()
	if c == nil || c.Store == nil {
		return errors.New("cache: configuração sem backend")
	}
	return c.Store.Clear(ctx, c.Prefix)
}

// Remember devolve o valor de key ou executa load e grava o resultado, como
// Cache::remember(). Erros de load não são gravados.
func Remember[T any](ctx context.Context, c *Cache, key string, load func(context.Context) (T, error)) (T, error) {
	var value T
	found, err := c.Read(ctx, key, &value)
	if err != nil || found {
		return value, err
	}
	value, err = load(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	return value, c.Write(ctx, key, value)
}

// Registry reúne as configurações nomeadas da aplicação.
type Registry struct {
	mu      sync.RWMutex
	configs map[string]*Cache
}

type registryKey struct{}

// WithRegistry disponibiliza os perfis da aplicação no contexto.
func WithRegistry(ctx context.Context, registry *Registry) context.Context {
	return context.WithValue(ctx, registryKey{}, registry)
}

// FromContext obtém os perfis configurados para a aplicação.
func FromContext(ctx context.Context) (*Registry, bool) {
	registry, ok := ctx.Value(registryKey{}).(*Registry)
	return registry, ok && registry != nil
}

// Add registra a configuração; o nome não pode se repetir.
func (r *Registry) Add(c *Cache) error {
	if err := c.check("x"); err != nil {
		return err
	}
	if err := checkKey(c.Name); err != nil || c.Name == "." || c.Name == ".." {
		return fmt.Errorf("cache: nome de configuração inválido %q", c.Name)
	}
	for _, group := range c.Groups {
		if err := checkKey(group); err != nil {
			return fmt.Errorf("cache: grupo inválido na configuração %q: %w", c.Name, err)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.configs == nil {
		r.configs = make(map[string]*Cache)
	}
	if _, ok := r.configs[c.Name]; ok {
		return fmt.Errorf("cache: configuração %q já registrada", c.Name)
	}
	r.configs[c.Name] = c
	return nil
}

// Get devolve a configuração pelo nome.
func (r *Registry) Get(name string) (*Cache, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.configs[name]
	return c, ok
}

// Names lista as configurações em ordem alfabética.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.configs))
	for name := range r.configs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ClearGroup invalida group em todas as configurações que o declaram, como
// Cache::clearGroup() combinado com Cache::groupConfigs(). Devolve os nomes
// das configurações afetadas.
func (r *Registry) ClearGroup(ctx context.Context, group string) ([]string, error) {
	var cleared []string
	for _, name := range r.Names() {
		c, _ := r.Get(name)
		for _, g := range c.Groups {
			if g != group {
				continue
			}
			if err := c.ClearGroup(ctx, group); err != nil {
				return cleared, err
			}
			cleared = append(cleared, name)
		}
	}
	if len(cleared) == 0 {
		return nil, fmt.Errorf("cache: nenhuma configuração declara o grupo %q", group)
	}
	return cleared, nil
}

// Lookup registra uma leitura: configuração, chave e se houve acerto.
type Lookup struct {
	Config string `json:"config"`
	Key    string `json:"key"`
	Hit    bool   `json:"hit"`
}

// Trace acumula as leituras feitas com um contexto, para diagnóstico.
type Trace struct {
	mu      sync.Mutex
	lookups []Lookup
}

type traceKey struct{}

// WithTrace devolve um contexto cujas leituras ficam registradas no Trace.
func WithTrace(ctx context.Context) (context.Context, *Trace) {
	t := &Trace{}
	return context.WithValue(ctx, traceKey{}, t), t
}

// Lookups devolve uma cópia das leituras na ordem em que aconteceram.
func (t *Trace) Lookups() []Lookup {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Lookup(nil), t.lookups...)
}

func record(ctx context.Context, config, key string, hit bool) {
	if t, ok := ctx.Value(traceKey{}).(*Trace); ok {
		t.mu.Lock()
		t.lookups = append(t.lookups, Lookup{Config: config, Key: key, Hit: hit})
		t.mu.Unlock()
	}
}
