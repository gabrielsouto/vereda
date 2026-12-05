package lock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/bradfitz/gomemcache/memcache"
	"github.com/gofrs/flock"
	"github.com/redis/go-redis/v9"
)

// Null aceita tudo e nada guarda, como o NullLockEngine: a aquisição sempre
// funciona e o recurso nunca aparece travado. Serve para desligar os locks
// em testes ou em instalações de um só processo.
type Null struct{}

func (Null) Acquire(ctx context.Context, _, _ string, _ time.Duration) (bool, error) {
	return ctx.Err() == nil, ctx.Err()
}
func (Null) Release(ctx context.Context, _, _ string) (bool, error) {
	return ctx.Err() == nil, ctx.Err()
}
func (Null) Refresh(ctx context.Context, _, _ string, _ time.Duration) (bool, error) {
	return ctx.Err() == nil, ctx.Err()
}
func (Null) IsLocked(ctx context.Context, _ string) (bool, error) { return false, ctx.Err() }
func (Null) ForceRelease(ctx context.Context, _ string) error     { return ctx.Err() }

// Redis guarda o token na chave do lock com SET NX e prazo, como o
// RedisLockEngine. Liberação e renovação conferem o token num script Lua,
// então só o titular as executa. Com o mesmo prefixo ("lock_" no Cake), uma
// aplicação Go e uma CakePHP disputam os mesmos locks.
type Redis struct {
	Client redis.UniversalClient
}

// OpenRedis conecta pela URL (redis://usuario:senha@host:6379/0) e confere
// o servidor com PING.
func OpenRedis(ctx context.Context, url string) (*Redis, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(options)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}
	return &Redis{Client: client}, nil
}

var (
	redisRelease = redis.NewScript(`if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("DEL", KEYS[1]) else return 0 end`)
	redisRefresh = redis.NewScript(`if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("PEXPIRE", KEYS[1], ARGV[2]) else return 0 end`)
)

func (r *Redis) Acquire(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	return r.Client.SetNX(ctx, key, token, ttl).Result()
}

func (r *Redis) Release(ctx context.Context, key, token string) (bool, error) {
	n, err := redisRelease.Run(ctx, r.Client, []string{key}, token).Int()
	return n == 1, err
}

func (r *Redis) Refresh(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	n, err := redisRefresh.Run(ctx, r.Client, []string{key}, token, ttl.Milliseconds()).Int()
	return n == 1, err
}

func (r *Redis) IsLocked(ctx context.Context, key string) (bool, error) {
	n, err := r.Client.Exists(ctx, key).Result()
	return n == 1, err
}

func (r *Redis) ForceRelease(ctx context.Context, key string) error {
	return r.Client.Del(ctx, key).Err()
}

// Memcached usa o comando add, atômico entre processos, como o
// MemcachedLockEngine. O token é o valor da chave. A liberação confere o
// token e remove a chave com CAS: se outro processo adquiriu entre a leitura
// e a remoção, a remoção falha em vez de apagar o lock alheio.
type Memcached struct {
	Client *memcache.Client
}

// OpenMemcached conecta aos servidores ("host:porta") e confere a conexão.
func OpenMemcached(servers ...string) (*Memcached, error) {
	if len(servers) == 0 {
		return nil, errors.New("lock: informe ao menos um servidor Memcached")
	}
	client := memcache.New(servers...)
	if err := client.Ping(); err != nil {
		return nil, err
	}
	return &Memcached{Client: client}, nil
}

// seconds arredonda para cima: o Memcached conta o prazo em segundos.
func seconds(ttl time.Duration) int32 {
	return int32(max(1, (ttl+time.Second-1)/time.Second))
}

func (m *Memcached) Acquire(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	err := m.Client.Add(&memcache.Item{Key: key, Value: []byte(token), Expiration: seconds(ttl)})
	if errors.Is(err, memcache.ErrNotStored) {
		return false, nil
	}
	return err == nil, err
}

// owned lê a chave e informa se o token ainda é o titular.
func (m *Memcached) owned(ctx context.Context, key, token string) (*memcache.Item, bool, error) {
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
	return item, string(item.Value) == token, nil
}

func (m *Memcached) Release(ctx context.Context, key, token string) (bool, error) {
	item, ok, err := m.owned(ctx, key, token)
	if err != nil || !ok {
		return false, err
	}
	// O Memcached não tem "delete com CAS"; um CAS com prazo vencido no
	// passado grava só se ninguém mexeu na chave e a faz expirar na hora.
	item.Expiration = -1
	err = m.Client.CompareAndSwap(item)
	if errors.Is(err, memcache.ErrCASConflict) || errors.Is(err, memcache.ErrNotStored) || errors.Is(err, memcache.ErrCacheMiss) {
		return false, nil
	}
	return err == nil, err
}

func (m *Memcached) Refresh(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	item, ok, err := m.owned(ctx, key, token)
	if err != nil || !ok {
		return false, err
	}
	item.Expiration = seconds(ttl)
	err = m.Client.CompareAndSwap(item)
	if errors.Is(err, memcache.ErrCASConflict) || errors.Is(err, memcache.ErrNotStored) || errors.Is(err, memcache.ErrCacheMiss) {
		return false, nil
	}
	return err == nil, err
}

func (m *Memcached) IsLocked(ctx context.Context, key string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	_, err := m.Client.Get(key)
	if errors.Is(err, memcache.ErrCacheMiss) {
		return false, nil
	}
	return err == nil, err
}

func (m *Memcached) ForceRelease(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.Client.Delete(key); err != nil && !errors.Is(err, memcache.ErrCacheMiss) {
		return err
	}
	return nil
}

// File usa o lock do sistema operacional sobre um arquivo por recurso em
// Dir, como o FileLockEngine: flock no Linux e no macOS, LockFileEx no
// Windows. O lock pertence ao processo que mantém o arquivo aberto e cai
// sozinho se ele terminar. O token, o prazo e o instante da aquisição ficam
// num arquivo .json ao lado, gravado só pelo titular.
//
// Prazo vencido: como no Cake, a próxima aquisição remove o arquivo vencido
// e cria outro. No Linux e no macOS isso toma o lock de um titular ainda
// vivo; no Windows o arquivo aberto não pode ser removido, então o lock
// vencido só passa adiante quando o titular libera ou termina. Em todos os
// sistemas o titular anterior descobre a perda ao renovar ou liberar, porque
// o token gravado deixou de ser o dele.
type File struct {
	Dir string
	Now func() time.Time

	mu      sync.Mutex
	handles map[string]*flock.Flock
}

type fileMeta struct {
	Token      string  `json:"token"`
	TTL        float64 `json:"ttl"`
	AcquiredAt float64 `json:"acquired_at"`
}

var unsafeName = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

func (f *File) paths(key string) (lockPath, metaPath string) {
	base := filepath.Join(f.Dir, unsafeName.ReplaceAllString(key, "_"))
	return base + ".lock", base + ".json"
}

func (f *File) now() time.Time { return clockNow(f.Now) }

func unixSeconds(t time.Time) float64 { return float64(t.UnixMicro()) / 1e6 }

func readMeta(path string) (fileMeta, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fileMeta{}, false
	}
	var meta fileMeta
	return meta, json.Unmarshal(raw, &meta) == nil && meta.Token != ""
}

// removeStale apaga o lock cujo prazo venceu, pelo prazo gravado pelo
// titular ou, sem ele, pela data do arquivo e o prazo pedido agora.
func (f *File) removeStale(lockPath, metaPath string, ttl time.Duration) {
	now := unixSeconds(f.now())
	if meta, ok := readMeta(metaPath); ok {
		if now <= meta.AcquiredAt+meta.TTL {
			return
		}
	} else if info, err := os.Stat(lockPath); err != nil || f.now().Sub(info.ModTime()) <= ttl {
		return
	}
	if os.Remove(lockPath) == nil {
		_ = os.Remove(metaPath)
	}
}

func (f *File) writeMeta(path, token string, ttl time.Duration) error {
	raw, err := json.Marshal(fileMeta{Token: token, TTL: ttl.Seconds(), AcquiredAt: unixSeconds(f.now())})
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func (f *File) Acquire(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := os.MkdirAll(f.Dir, 0o755); err != nil {
		return false, err
	}
	lockPath, metaPath := f.paths(key)
	f.removeStale(lockPath, metaPath, ttl)
	handle := flock.New(lockPath)
	ok, err := handle.TryLock()
	if err != nil || !ok {
		_ = handle.Close()
		return false, err
	}
	if err := f.writeMeta(metaPath, token, ttl); err != nil {
		_ = handle.Close()
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.handles == nil {
		f.handles = make(map[string]*flock.Flock)
	}
	if old := f.handles[key]; old != nil {
		_ = old.Close() // lock vencido deste mesmo processo, tomado acima
	}
	f.handles[key] = handle
	return true, nil
}

// holder devolve o arquivo aberto e se o token gravado ainda é o informado.
func (f *File) holder(key, token string) (*flock.Flock, bool) {
	_, metaPath := f.paths(key)
	f.mu.Lock()
	handle := f.handles[key]
	f.mu.Unlock()
	if handle == nil {
		return nil, false
	}
	meta, ok := readMeta(metaPath)
	return handle, ok && meta.Token == token
}

func (f *File) forget(key string, handle *flock.Flock) {
	f.mu.Lock()
	if f.handles[key] == handle {
		delete(f.handles, key)
	}
	f.mu.Unlock()
	_ = handle.Close()
}

func (f *File) Release(ctx context.Context, key, token string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	handle, ok := f.holder(key, token)
	if handle == nil {
		return false, nil
	}
	if !ok {
		// Outro processo assumiu depois do prazo: solta o arquivo antigo
		// sem tocar no lock dele.
		f.forget(key, handle)
		return false, nil
	}
	lockPath, metaPath := f.paths(key)
	_ = os.Remove(metaPath)
	f.forget(key, handle)
	// Depois de soltar o lock; no Windows falha se outro processo já o
	// abriu, e então o arquivo continua sendo dele.
	_ = os.Remove(lockPath)
	return true, nil
}

func (f *File) Refresh(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	handle, ok := f.holder(key, token)
	if handle == nil || !ok {
		return false, nil
	}
	lockPath, metaPath := f.paths(key)
	if err := f.writeMeta(metaPath, token, ttl); err != nil {
		return false, err
	}
	now := f.now()
	_ = os.Chtimes(lockPath, now, now)
	return true, nil
}

// IsLocked tenta o lock num arquivo aberto à parte, como o FileLockEngine.
func (f *File) IsLocked(ctx context.Context, key string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	lockPath, _ := f.paths(key)
	if _, err := os.Stat(lockPath); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	f.mu.Lock()
	_, mine := f.handles[key]
	f.mu.Unlock()
	if mine {
		return true, nil
	}
	probe := flock.New(lockPath, flock.SetFlag(os.O_RDWR))
	ok, err := probe.TryLock()
	_ = probe.Close()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return !ok, nil
}

func (f *File) ForceRelease(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	handle := f.handles[key]
	delete(f.handles, key)
	f.mu.Unlock()
	if handle != nil {
		_ = handle.Close()
	}
	// O arquivo do lock sai primeiro: no Windows ele não sai enquanto outro
	// processo o mantém aberto, e então o titular continua intacto.
	lockPath, metaPath := f.paths(key)
	if err := os.Remove(lockPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("lock: %s está com outro processo: %w", key, err)
	}
	if err := os.Remove(metaPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
