package cache

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
)

// Null desativa um perfil de cache. Leituras sempre retornam ausência.
type Null struct{}

func (Null) Get(ctx context.Context, _ string) ([]byte, bool, error)            { return nil, false, ctx.Err() }
func (Null) Set(ctx context.Context, _ string, _ []byte, _ time.Duration) error { return ctx.Err() }
func (Null) Delete(ctx context.Context, _ string) error                         { return ctx.Err() }
func (Null) Clear(ctx context.Context, _ string) error                          { return ctx.Err() }

// Memory guarda os valores no processo, como o ArrayEngine do CakePHP.
// Now permite controlar o relógio nos testes.
type Memory struct {
	Now func() time.Time

	mu    sync.Mutex
	items map[string]memoryItem
}

type memoryItem struct {
	value   []byte
	expires time.Time
}

func now(clock func() time.Time) time.Time {
	if clock != nil {
		return clock()
	}
	return time.Now()
}

func expiry(clock func() time.Time, ttl time.Duration) time.Time {
	if ttl <= 0 {
		return time.Time{}
	}
	return now(clock).Add(ttl)
}

func (m *Memory) Get(_ context.Context, key string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.items[key]
	if !ok {
		return nil, false, nil
	}
	if !item.expires.IsZero() && !now(m.Now).Before(item.expires) {
		delete(m.items, key)
		return nil, false, nil
	}
	return bytes.Clone(item.value), true, nil
}

func (m *Memory) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.items == nil {
		m.items = make(map[string]memoryItem)
	}
	m.items[key] = memoryItem{value: bytes.Clone(value), expires: expiry(m.Now, ttl)}
	return nil
}

func (m *Memory) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, key)
	return nil
}

// Move transfere uma entrada ativa e conserva seu prazo de expiração.
func (m *Memory) Move(ctx context.Context, from, to string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.items[from]
	if !ok || (!item.expires.IsZero() && !now(m.Now).Before(item.expires)) {
		return false, nil
	}
	delete(m.items, from)
	m.items[to] = item
	return true, nil
}

func (m *Memory) Clear(_ context.Context, prefix string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key := range m.items {
		if strings.HasPrefix(key, prefix) {
			delete(m.items, key)
		}
	}
	return nil
}

// PurgeExpired remove entradas vencidas com o prefixo indicado.
func (m *Memory) PurgeExpired(ctx context.Context, prefix string, until time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var count int64
	for key, item := range m.items {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		if strings.HasPrefix(key, prefix) && !item.expires.IsZero() && !until.Before(item.expires) {
			delete(m.items, key)
			count++
		}
	}
	return count, ctx.Err()
}

// File guarda um arquivo por chave em Dir, como o FileEngine do CakePHP.
// Processos diferentes que usam a mesma pasta compartilham o cache. Cada
// arquivo começa com o instante de expiração (8 bytes, nanossegundos Unix;
// zero não expira) e é gravado num temporário renomeado, para que um leitor
// nunca veja um valor pela metade.
type File struct {
	Dir string
	Now func() time.Time
	// Private restringe as permissões de novos arquivos e pastas e mantém
	// o arquivo vencido até uma gravação ou remoção explícita.
	Private bool
}

func (f File) path(key string) (string, error) {
	if f.Dir == "" {
		return "", errors.New("cache: File sem pasta")
	}
	// A chave completa junta prefixo, versões de grupos e a chave, todos no
	// alfabeto validado por Cache; aqui só se garante que não sai da pasta.
	if !fileKey.MatchString(key) || strings.Contains(key, "..") {
		return "", errors.New("cache: chave inválida para arquivo")
	}
	return filepath.Join(f.Dir, key+".cache"), nil
}

func (f File) Get(_ context.Context, key string) ([]byte, bool, error) {
	path, err := f.path(key)
	if err != nil {
		return nil, false, err
	}
	raw, err := readRetry(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if len(raw) < 8 {
		return nil, false, nil
	}
	if expires := int64(binary.BigEndian.Uint64(raw)); expires != 0 && now(f.Now).UnixNano() >= expires {
		// No modo privado, não remova pelo nome após ler. Outra instância
		// pode ter trocado o arquivo por uma sessão renovada nesse intervalo.
		if !f.Private {
			_ = os.Remove(path)
		}
		return nil, false, nil
	}
	return raw[8:], true, nil
}

func (f File) Set(ctx context.Context, key string, value []byte, ttl time.Duration) (err error) {
	path, err := f.path(key)
	if err != nil {
		return err
	}
	dirMode, fileMode := fs.FileMode(0o755), fs.FileMode(0o644)
	if f.Private {
		dirMode, fileMode = 0o700, 0o600
	}
	if err := os.MkdirAll(f.Dir, dirMode); err != nil {
		return err
	}
	if f.Private {
		unlock, lockErr := f.lock(ctx)
		if lockErr != nil {
			return lockErr
		}
		defer func() { err = errors.Join(err, unlock()) }()
	}
	header := make([]byte, 8)
	if e := expiry(f.Now, ttl); !e.IsZero() {
		if !time.Unix(0, e.UnixNano()).Equal(e) {
			return errors.New("cache: expiração fora do intervalo do cache em arquivo")
		}
		binary.BigEndian.PutUint64(header, uint64(e.UnixNano()))
	}
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		return err
	}
	temp := path + "." + hex.EncodeToString(suffix) + ".tmp"
	file, err := os.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode)
	if err != nil {
		return err
	}
	_, err = file.Write(append(header, value...))
	if err = errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if err := renameRetry(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

func (f File) Delete(ctx context.Context, key string) (err error) {
	path, err := f.path(key)
	if err != nil {
		return err
	}
	if f.Private {
		unlock, lockErr := f.lock(ctx)
		if errors.Is(lockErr, fs.ErrNotExist) {
			return nil
		}
		if lockErr != nil {
			return lockErr
		}
		defer func() { err = errors.Join(err, unlock()) }()
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Move renomeia o arquivo na mesma pasta. Se outra instância já o moveu ou
// revogou a entrada, a origem terá desaparecido e esta operação perde.
func (f File) Move(ctx context.Context, from, to string) (_ bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	source, err := f.path(from)
	if err != nil {
		return false, err
	}
	unlock, err := f.lock(ctx)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	target, err := f.path(to)
	if err != nil {
		return false, err
	}
	// Consulte a expiração sem remover o arquivo, que outro processo pode
	// estar renovando agora. O registro guarda a expiração no próprio arquivo.
	check := f
	check.Private = true
	if _, found, err := check.Get(ctx, from); !found || err != nil {
		return false, err
	}
	if err := renameRetry(source, target); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (f File) Clear(ctx context.Context, prefix string) (err error) {
	if f.Private {
		unlock, lockErr := f.lock(ctx)
		if errors.Is(lockErr, fs.ErrNotExist) {
			return nil
		}
		if lockErr != nil {
			return lockErr
		}
		defer func() { err = errors.Join(err, unlock()) }()
	}
	entries, err := os.ReadDir(f.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".cache") {
			if err := os.Remove(filepath.Join(f.Dir, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// PurgeExpired remove entradas vencidas do cache privado. O mesmo bloqueio
// das gravações mantém a leitura do vencimento e a remoção indivisíveis.
func (f File) PurgeExpired(ctx context.Context, prefix string, until time.Time) (_ int64, err error) {
	if !f.Private {
		return 0, errors.New("cache: limpeza de expirados exige cache em arquivo privado")
	}
	unlock, err := f.lock(ctx)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	entries, err := os.ReadDir(f.Dir)
	if err != nil {
		return 0, err
	}
	var count int64
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".cache") {
			continue
		}
		path := filepath.Join(f.Dir, name)
		expires, err := expirationHeader(path)
		if err != nil {
			return count, err
		}
		if expires.IsZero() || until.Before(expires) {
			continue
		}
		if err := os.Remove(path); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return count, err
		}
		count++
	}
	return count, nil
}

func expirationHeader(path string) (time.Time, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	var header [8]byte
	_, readErr := io.ReadFull(file, header[:])
	if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
		readErr = nil
		header = [8]byte{}
	}
	if err := errors.Join(readErr, file.Close()); err != nil {
		return time.Time{}, err
	}
	if stamp := int64(binary.BigEndian.Uint64(header[:])); stamp != 0 {
		return time.Unix(0, stamp), nil
	}
	return time.Time{}, nil
}

func (f File) lock(ctx context.Context) (func() error, error) {
	if f.Dir == "" {
		return nil, errors.New("cache: File sem pasta")
	}
	lock := flock.New(filepath.Join(f.Dir, ".vereda-cache.lock"), flock.SetPermissions(0o600))
	ok, err := lock.TryLockContext(ctx, 5*time.Millisecond)
	if err != nil || !ok {
		_ = lock.Close()
		if err == nil {
			err = ctx.Err()
			if err == nil {
				err = errors.New("cache: bloqueio de arquivo indisponível")
			}
		}
		return nil, err
	}
	return lock.Close, nil
}

var fileKey = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// No Windows, renomear sobre um arquivo aberto por outro processo falha por
// um instante; as operações tentam de novo antes de desistir.
func renameRetry(from, to string) error {
	var err error
	for range 20 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return err
}

func readRetry(path string) ([]byte, error) {
	var raw []byte
	var err error
	for range 20 {
		raw, err = os.ReadFile(path)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return raw, err
		}
		time.Sleep(5 * time.Millisecond)
	}
	return raw, err
}
