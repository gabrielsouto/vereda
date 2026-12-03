package lock

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gabrielsouto/vereda/migrate"
)

func clockNow(now func() time.Time) time.Time {
	if now != nil {
		return now()
	}
	return time.Now()
}

// Memory guarda os locks no processo. Serve a testes e a aplicações de um
// só processo; Now permite controlar o relógio.
type Memory struct {
	Now func() time.Time

	mu    sync.Mutex
	locks map[string]memoryLock
}

type memoryLock struct {
	token   string
	expires time.Time
}

func (m *Memory) live(key string) (memoryLock, bool) {
	l, ok := m.locks[key]
	return l, ok && clockNow(m.Now).Before(l.expires)
}

func (m *Memory) Acquire(_ context.Context, key, token string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, held := m.live(key); held {
		return false, nil
	}
	if m.locks == nil {
		m.locks = make(map[string]memoryLock)
	}
	m.locks[key] = memoryLock{token: token, expires: clockNow(m.Now).Add(ttl)}
	return true, nil
}

func (m *Memory) Release(_ context.Context, key, token string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if l, held := m.live(key); !held || l.token != token {
		return false, nil
	}
	delete(m.locks, key)
	return true, nil
}

func (m *Memory) Refresh(_ context.Context, key, token string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if l, held := m.live(key); !held || l.token != token {
		return false, nil
	}
	m.locks[key] = memoryLock{token: token, expires: clockNow(m.Now).Add(ttl)}
	return true, nil
}

func (m *Memory) IsLocked(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, held := m.live(key)
	return held, nil
}

func (m *Memory) ForceRelease(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.locks, key)
	return nil
}

// Table é o nome padrão da tabela do backend SQL.
const Table = "vereda_locks"

// SQL guarda os locks numa tabela do banco da aplicação, compartilhada por
// todos os processos que usam a mesma base: name é a chave primária, token
// identifica o titular e expires_at é o prazo em milissegundos Unix. A
// aquisição remove a linha vencida e insere a nova; como o nome é a chave,
// dois processos não inserem o mesmo lock. Release e Refresh filtram pelo
// token, então o titular anterior não toca a aquisição seguinte.
//
// O prazo usa o relógio da aplicação (Now): os processos devem ter os
// relógios sincronizados.
type SQL struct {
	DB      *sql.DB
	Dialect migrate.Dialect
	// Table substitui vereda_locks.
	Table string
	Now   func() time.Time
}

// CreateTable cria a tabela, se ainda não existir.
func (s SQL) CreateTable(ctx context.Context) error {
	columns := " (name VARCHAR(190) NOT NULL PRIMARY KEY, token CHAR(32) NOT NULL, expires_at BIGINT NOT NULL)"
	statement := "CREATE TABLE IF NOT EXISTS " + s.table() + columns
	if s.Dialect == migrate.SQLServer {
		statement = "IF OBJECT_ID('" + s.table() + "', 'U') IS NULL CREATE TABLE " + s.table() +
			strings.Replace(columns, "VARCHAR", "NVARCHAR", 1)
	}
	_, err := s.DB.ExecContext(ctx, statement)
	return err
}

func (s SQL) table() string {
	if s.Table != "" {
		return s.Table
	}
	return Table
}

// bind troca ? por @pN no SQL Server.
func (s SQL) bind(statement string) string {
	if s.Dialect != migrate.SQLServer {
		return statement
	}
	var b strings.Builder
	n := 0
	for _, r := range statement {
		if r == '?' {
			n++
			b.WriteString("@p" + strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (s SQL) exec(ctx context.Context, statement string, args ...any) (int64, error) {
	switch s.Dialect {
	case migrate.SQLite, migrate.SQLServer, migrate.MySQL:
	default:
		return 0, fmt.Errorf("lock: dialeto desconhecido %q", s.Dialect)
	}
	result, err := s.DB.ExecContext(ctx, s.bind(strings.ReplaceAll(statement, "{table}", s.table())), args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s SQL) millis() int64 { return clockNow(s.Now).UnixMilli() }

func (s SQL) Acquire(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	now := s.millis()
	if _, err := s.exec(ctx, "DELETE FROM {table} WHERE name = ? AND expires_at <= ?", key, now); err != nil {
		return false, err
	}
	// O INSERT condicional evita o erro de chave na disputa comum; se dois
	// processos passarem juntos pela condição, a chave primária recusa o
	// segundo e a linha do outro titular confirma que o recurso está ocupado.
	inserted, err := s.exec(ctx, "INSERT INTO {table} (name, token, expires_at) SELECT ?, ?, ? "+
		s.fromDual()+"WHERE NOT EXISTS (SELECT 1 FROM {table} WHERE name = ?)",
		key, token, now+ttl.Milliseconds(), key)
	if err != nil {
		if held, checkErr := s.IsLocked(ctx, key); checkErr == nil && held {
			return false, nil
		}
		return false, err
	}
	return inserted == 1, nil
}

func (s SQL) fromDual() string {
	if s.Dialect == migrate.MySQL {
		return "FROM DUAL "
	}
	return ""
}

func (s SQL) Release(ctx context.Context, key, token string) (bool, error) {
	n, err := s.exec(ctx, "DELETE FROM {table} WHERE name = ? AND token = ? AND expires_at > ?", key, token, s.millis())
	return n == 1, err
}

func (s SQL) Refresh(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	now := s.millis()
	n, err := s.exec(ctx, "UPDATE {table} SET expires_at = ? WHERE name = ? AND token = ? AND expires_at > ?",
		now+ttl.Milliseconds(), key, token, now)
	return n == 1, err
}

func (s SQL) IsLocked(ctx context.Context, key string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, s.bind("SELECT COUNT(*) FROM "+s.table()+" WHERE name = ? AND expires_at > ?"),
		key, s.millis()).Scan(&n)
	return n > 0, err
}

func (s SQL) ForceRelease(ctx context.Context, key string) error {
	_, err := s.exec(ctx, "DELETE FROM {table} WHERE name = ?", key)
	return err
}
