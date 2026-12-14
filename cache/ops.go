package cache

import (
	"github.com/gabrielsouto/vereda/telemetry"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"time"
)

// ErrNotSupported indica que o backend não oferece a operação atômica, como o
// FileEngine do Cake, que recusa increment e decrement.
var ErrNotSupported = errors.New("cache: operação não suportada pelo backend")

// ErrMiss indica que a chave não existe, por exemplo ao incrementar no
// Memcached, que não cria o contador.
var ErrMiss = errors.New("cache: chave ausente")

// Adder grava somente se a chave não existir, numa operação atômica do backend.
type Adder interface {
	Add(ctx context.Context, key string, value []byte, ttl time.Duration) (bool, error)
}

// Counter soma delta ao contador guardado como número decimal.
type Counter interface {
	Increment(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error)
}

// Add grava value só se key não existir, como Cache::add(). Devolve false
// quando a chave já existia.
func (c *Cache) Add(ctx context.Context, key string, value any) (added bool, err error) {
	finish := telemetry.Begin(ctx, telemetry.CacheAdd)
	defer func() { finish(telemetry.Lookup(added, err)) }()
	full, err := c.key(ctx, key)
	if err != nil {
		return false, err
	}
	raw, err := encode(value)
	if err != nil {
		return false, fmt.Errorf("cache: %s/%s: %w", c.Name, key, err)
	}
	if adder, ok := c.Store.(Adder); ok {
		return adder.Add(ctx, full, raw, c.Duration)
	}
	// Como no CacheEngine do Cake: leitura seguida de gravação, sem atomicidade.
	if _, found, err := c.Store.Get(ctx, full); err != nil || found {
		return false, err
	}
	return true, c.Store.Set(ctx, full, raw, c.Duration)
}

// Increment soma offset ao contador e devolve o novo valor, como
// Cache::increment(). Read em um *int (ou outro inteiro) lê o contador.
func (c *Cache) Increment(ctx context.Context, key string, offset int64) (value int64, err error) {
	finish := telemetry.Begin(ctx, telemetry.CacheCounter)
	defer func() { finish(telemetry.Result(err)) }()
	if offset < 0 {
		return 0, ErrNegativeOffset
	}
	return c.step(ctx, key, offset)
}

// Decrement subtrai offset do contador, como Cache::decrement().
func (c *Cache) Decrement(ctx context.Context, key string, offset int64) (value int64, err error) {
	finish := telemetry.Begin(ctx, telemetry.CacheCounter)
	defer func() { finish(telemetry.Result(err)) }()
	if offset < 0 {
		return 0, ErrNegativeOffset
	}
	return c.step(ctx, key, -offset)
}

// ErrNegativeOffset recusa deslocamento negativo, como o Cake.
var ErrNegativeOffset = errors.New("cache: o deslocamento não pode ser negativo")

func (c *Cache) step(ctx context.Context, key string, offset int64) (int64, error) {
	full, err := c.key(ctx, key)
	if err != nil {
		return 0, err
	}
	counter, ok := c.Store.(Counter)
	if !ok {
		return 0, ErrNotSupported
	}
	return counter.Increment(ctx, full, offset, c.Duration)
}

// ReadMany lê várias chaves e devolve as encontradas, como Cache::readMany().
// newValue cria o destino de cada leitura.
func ReadMany[T any](ctx context.Context, c *Cache, keys []string) (map[string]T, error) {
	values := make(map[string]T, len(keys))
	for _, key := range keys {
		var value T
		found, err := c.Read(ctx, key, &value)
		if err != nil {
			return values, err
		}
		if found {
			values[key] = value
		}
	}
	return values, nil
}

// WriteMany grava todas as entradas, como Cache::writeMany().
func (c *Cache) WriteMany(ctx context.Context, values map[string]any) error {
	for key, value := range values {
		if err := c.Write(ctx, key, value); err != nil {
			return err
		}
	}
	return nil
}

// DeleteMany remove as chaves, como Cache::deleteMany().
func (c *Cache) DeleteMany(ctx context.Context, keys []string) error {
	for _, key := range keys {
		if err := c.Delete(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

// counterValue lê um contador gravado em texto decimal por Increment.
func counterValue(raw []byte, dst any) bool {
	n, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil {
		return false
	}
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return false
	}
	switch e := v.Elem(); e.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if e.OverflowInt(n) {
			return false
		}
		e.SetInt(n)
		return true
	case reflect.Interface:
		e.Set(reflect.ValueOf(n))
		return true
	}
	return false
}

// Add e Increment do backend em memória, como o ArrayEngine: o contador
// ausente começa em zero.
func (m *Memory) Add(_ context.Context, key string, value []byte, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item, ok := m.items[key]; ok && (item.expires.IsZero() || now(m.Now).Before(item.expires)) {
		return false, nil
	}
	if m.items == nil {
		m.items = make(map[string]memoryItem)
	}
	m.items[key] = memoryItem{value: append([]byte(nil), value...), expires: expiry(m.Now, ttl)}
	return true, nil
}

func (m *Memory) Increment(_ context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.items == nil {
		m.items = make(map[string]memoryItem)
	}
	var current int64
	item, ok := m.items[key]
	if ok && (item.expires.IsZero() || now(m.Now).Before(item.expires)) {
		n, err := strconv.ParseInt(string(item.value), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("cache: %s não é um contador", key)
		}
		current = n
	} else {
		item.expires = expiry(m.Now, ttl)
	}
	current += delta
	m.items[key] = memoryItem{value: []byte(strconv.FormatInt(current, 10)), expires: item.expires}
	return current, nil
}

// O backend nulo aceita as operações e nada guarda. Como o NullEngine, add
// informa sucesso, increment devolve 1 e decrement devolve 0.
func (Null) Add(ctx context.Context, _ string, _ []byte, _ time.Duration) (bool, error) {
	return ctx.Err() == nil, ctx.Err()
}

func (Null) Increment(ctx context.Context, _ string, delta int64, _ time.Duration) (int64, error) {
	if delta < 0 {
		return 0, ctx.Err()
	}
	return 1, ctx.Err()
}

// Connect abre o backend e, se ele falhar, usa fallback, como a opção
// fallback das configurações de cache do Cake. Sem fallback, devolve o erro.
// report recebe a falha quando o fallback é usado.
func Connect(ctx context.Context, open func(context.Context) (Store, error), fallback Store, report func(error)) (Store, error) {
	store, err := open(ctx)
	if err == nil {
		return store, nil
	}
	if fallback == nil {
		return nil, err
	}
	if report != nil {
		report(err)
	}
	return fallback, nil
}
