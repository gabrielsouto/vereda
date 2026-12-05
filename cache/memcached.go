package cache

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bradfitz/gomemcache/memcache"
)

// Memcached guarda o cache em servidores Memcached, como o MemcachedEngine do
// CakePHP. Servers recebe "host:porta" de cada servidor.
type Memcached struct {
	Client  *memcache.Client
	Servers []string
}

// OpenMemcached conecta aos servidores e confere a conexão.
func OpenMemcached(servers ...string) (*Memcached, error) {
	if len(servers) == 0 {
		return nil, errors.New("cache: informe ao menos um servidor Memcached")
	}
	client := memcache.New(servers...)
	if err := client.Ping(); err != nil {
		return nil, err
	}
	return &Memcached{Client: client, Servers: servers}, nil
}

// expiration converte a duração em segundos. Acima de 30 dias o Memcached
// interpreta o número como instante Unix, como faz o MemcachedEngine.
func expiration(ttl time.Duration) int32 {
	if ttl <= 0 {
		return 0
	}
	seconds := int64((ttl + time.Second - 1) / time.Second)
	if seconds > 30*24*3600 {
		return int32(time.Now().Unix() + seconds)
	}
	return int32(seconds)
}

func (m *Memcached) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	item, err := m.Client.Get(key)
	if errors.Is(err, memcache.ErrCacheMiss) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return item.Value, true, nil
}

func (m *Memcached) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return m.Client.Set(&memcache.Item{Key: key, Value: value, Expiration: expiration(ttl)})
}

func (m *Memcached) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.Client.Delete(key); err != nil && !errors.Is(err, memcache.ErrCacheMiss) {
		return err
	}
	return nil
}

// Add usa o comando add do Memcached, atômico entre processos.
func (m *Memcached) Add(ctx context.Context, key string, value []byte, ttl time.Duration) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	err := m.Client.Add(&memcache.Item{Key: key, Value: value, Expiration: expiration(ttl)})
	if errors.Is(err, memcache.ErrNotStored) {
		return false, nil
	}
	return err == nil, err
}

// Increment usa incr e decr. Como no Memcached (e no MemcachedEngine), o
// contador precisa existir e não fica negativo: decr para em zero.
func (m *Memcached) Increment(ctx context.Context, key string, delta int64, _ time.Duration) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	var value uint64
	var err error
	if delta >= 0 {
		value, err = m.Client.Increment(key, uint64(delta))
	} else {
		value, err = m.Client.Decrement(key, uint64(-delta))
	}
	if errors.Is(err, memcache.ErrCacheMiss) {
		return 0, ErrMiss
	}
	return int64(value), err
}

// Clear lista as chaves com "lru_crawler metadump all", o mesmo recurso que o
// getAllKeys() do MemcachedEngine usa, e remove as que têm o prefixo.
func (m *Memcached) Clear(ctx context.Context, prefix string) error {
	for _, server := range m.Servers {
		keys, err := metadump(ctx, server)
		if err != nil {
			return err
		}
		for _, key := range keys {
			if strings.HasPrefix(key, prefix) {
				if err := m.Delete(ctx, key); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func metadump(ctx context.Context, server string) ([]string, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", server)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	}
	if _, err := fmt.Fprint(conn, "lru_crawler metadump all\r\n"); err != nil {
		return nil, err
	}
	var keys []string
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "END" {
			return keys, nil
		}
		if strings.HasPrefix(line, "ERROR") || strings.HasPrefix(line, "BUSY") {
			return nil, fmt.Errorf("cache: memcached %s: %s", server, line)
		}
		for _, field := range strings.Fields(line) {
			if raw, ok := strings.CutPrefix(field, "key="); ok {
				key, err := url.QueryUnescape(raw)
				if err != nil {
					return nil, err
				}
				keys = append(keys, key)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("cache: resposta incompleta do memcached " + strconv.Quote(server))
}
