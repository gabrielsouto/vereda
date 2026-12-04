package cache

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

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

func (f File) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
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

func (f File) Delete(_ context.Context, key string) error {
	path, err := f.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (f File) Clear(_ context.Context, prefix string) error {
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
