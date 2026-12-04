package queue

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gabrielsouto/vereda/migrate"
)

// Table é o nome padrão da tabela do backend SQL.
const Table = "vereda_jobs"

// SQL guarda os jobs numa tabela da base, compartilhada pelos processos que
// enfileiram e pelos workers. A reserva escolhe candidatos disponíveis e os
// marca com um UPDATE condicional pela chave primária: só um worker vê a
// linha afetada, nos três bancos, sem depender de SKIP LOCKED. Os instantes são milissegundos Unix
// do relógio da aplicação.
type SQL struct {
	DB      *sql.DB
	Dialect migrate.Dialect
	// Table substitui vereda_jobs.
	Table string
}

func (s SQL) table() string {
	if s.Table != "" {
		return s.Table
	}
	return Table
}

// CreateTable cria a tabela e o índice da fila, se ainda não existirem.
func (s SQL) CreateTable(ctx context.Context) error {
	id, text, prefix := "id INTEGER PRIMARY KEY AUTOINCREMENT", "TEXT", "CREATE TABLE IF NOT EXISTS "
	switch s.Dialect {
	case migrate.SQLServer:
		id, text, prefix = "id BIGINT IDENTITY(1,1) PRIMARY KEY", "NVARCHAR(MAX)", "IF OBJECT_ID('"+s.table()+"', 'U') IS NULL CREATE TABLE "
	case migrate.MySQL:
		id = "id BIGINT AUTO_INCREMENT PRIMARY KEY"
	case migrate.SQLite:
	default:
		return fmt.Errorf("queue: dialeto desconhecido %q", s.Dialect)
	}
	statement := prefix + s.table() + " (" + id + ", queue VARCHAR(64) NOT NULL, job VARCHAR(190) NOT NULL, payload " + text +
		" NOT NULL, state VARCHAR(16) NOT NULL, attempts INT NOT NULL, max_attempts INT NOT NULL, available_at BIGINT NOT NULL," +
		" reserved_by VARCHAR(100) NULL, reserved_until BIGINT NULL, last_error " + text + " NULL, created_at BIGINT NOT NULL," +
		" finished_at BIGINT NULL)"
	if _, err := s.DB.ExecContext(ctx, statement); err != nil {
		return err
	}
	index := "CREATE INDEX IF NOT EXISTS " + s.table() + "_ready ON " + s.table() + " (queue, state, available_at)"
	switch s.Dialect {
	case migrate.SQLServer:
		index = "IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = '" + s.table() + "_ready') CREATE INDEX " +
			s.table() + "_ready ON " + s.table() + " (queue, state, available_at)"
	case migrate.MySQL:
		var n int
		if err := s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() "+
			"AND table_name = ? AND index_name = ?", s.table(), s.table()+"_ready").Scan(&n); err != nil || n > 0 {
			return err
		}
		index = "CREATE INDEX " + s.table() + "_ready ON " + s.table() + " (queue, state, available_at)"
	}
	_, err := s.DB.ExecContext(ctx, index)
	return err
}

// bind troca ? por @pN no SQL Server e {table} pelo nome da tabela.
func (s SQL) bind(statement string) string {
	statement = strings.ReplaceAll(statement, "{table}", s.table())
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
	result, err := s.DB.ExecContext(ctx, s.bind(statement), args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s SQL) Push(ctx context.Context, job Job) (int64, error) {
	columns := "(queue, job, payload, state, attempts, max_attempts, available_at, created_at)"
	args := []any{job.Queue, job.Name, string(job.Payload), string(Pending), 0, job.MaxAttempts, job.AvailableAt.UnixMilli(), time.Now().UnixMilli()}
	if s.Dialect == migrate.SQLServer {
		var id int64
		err := s.DB.QueryRowContext(ctx, s.bind("INSERT INTO {table} "+columns+" OUTPUT INSERTED.id VALUES (?, ?, ?, ?, ?, ?, ?, ?)"), args...).Scan(&id)
		return id, err
	}
	result, err := s.DB.ExecContext(ctx, s.bind("INSERT INTO {table} "+columns+" VALUES (?, ?, ?, ?, ?, ?, ?, ?)"), args...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (s SQL) Reserve(ctx context.Context, queue, token string, now time.Time, lease time.Duration) (*Job, error) {
	// Um deadlock do InnoDB ou do SQL Server desfaz só a instrução da
	// vítima; a reserva tenta de novo.
	for attempt := 0; ; attempt++ {
		job, err := s.reserve(ctx, queue, token, now, lease)
		if err == nil || attempt == 4 || !strings.Contains(strings.ToLower(err.Error()), "deadlock") {
			return job, err
		}
	}
}

// reserve lê candidatos sem lock e atualiza cada um pela chave primária, com
// a condição repetida no UPDATE: só um worker vê a linha afetada. Atualizar
// por id evita os locks de intervalo que um UPDATE por faixa do índice
// tomaria no MySQL. Reservas vencidas de jobs sem tentativas restantes
// viram falhas no caminho.
func (s SQL) reserve(ctx context.Context, queue, token string, now time.Time, lease time.Duration) (*Job, error) {
	at := now.UnixMilli()
	top, limit := "", " LIMIT 5"
	if s.Dialect == migrate.SQLServer {
		top, limit = "TOP (5) ", ""
	}
	for range 20 {
		rows, err := s.DB.QueryContext(ctx, s.bind("SELECT "+top+"id, state, attempts, max_attempts FROM {table} WHERE queue = ? AND "+
			"(state = 'pending' AND available_at <= ? OR state = 'reserved' AND reserved_until <= ?) ORDER BY available_at, id"+limit),
			queue, at, at)
		if err != nil {
			return nil, err
		}
		type candidate struct {
			id               int64
			state            State
			attempts, limitN int
		}
		var candidates []candidate
		for rows.Next() {
			var c candidate
			if err := rows.Scan(&c.id, &c.state, &c.attempts, &c.limitN); err != nil {
				rows.Close()
				return nil, err
			}
			candidates = append(candidates, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil || len(candidates) == 0 {
			return nil, err
		}
		for _, c := range candidates {
			if c.state == Reserved && c.attempts >= c.limitN {
				if _, err := s.exec(ctx, "UPDATE {table} SET state = 'failed', last_error = 'reserva expirada sem confirmação', "+
					"reserved_by = NULL, finished_at = ? WHERE id = ? AND state = 'reserved' AND reserved_until <= ? AND attempts >= max_attempts",
					at, c.id, at); err != nil {
					return nil, err
				}
				continue
			}
			won, err := s.exec(ctx, "UPDATE {table} SET state = 'reserved', reserved_by = ?, reserved_until = ?, attempts = attempts + 1 "+
				"WHERE id = ? AND (state = 'pending' AND available_at <= ? OR state = 'reserved' AND reserved_until <= ? AND attempts < max_attempts)",
				token, at+lease.Milliseconds(), c.id, at, at)
			if err != nil {
				return nil, err
			}
			if won == 1 {
				job, err := s.Get(ctx, c.id)
				if err != nil {
					return nil, err
				}
				return &job, nil
			}
		}
		// Todos os candidatos foram tomados ou falharam: a fila andou, e uma
		// nova leitura pode achar outros.
	}
	return nil, nil
}

func (s SQL) Ack(ctx context.Context, id int64, token string, now time.Time) (bool, error) {
	n, err := s.exec(ctx, "UPDATE {table} SET state = 'done', reserved_by = NULL, finished_at = ? WHERE id = ? AND state = 'reserved' AND reserved_by = ?",
		now.UnixMilli(), id, token)
	return n == 1, err
}

func (s SQL) Retry(ctx context.Context, id int64, token string, availableAt time.Time, reason string) (bool, error) {
	n, err := s.exec(ctx, "UPDATE {table} SET state = 'pending', reserved_by = NULL, reserved_until = NULL, available_at = ?, last_error = ? "+
		"WHERE id = ? AND state = 'reserved' AND reserved_by = ?", availableAt.UnixMilli(), reason, id, token)
	return n == 1, err
}

func (s SQL) Fail(ctx context.Context, id int64, token string, now time.Time, reason string) (bool, error) {
	n, err := s.exec(ctx, "UPDATE {table} SET state = 'failed', reserved_by = NULL, last_error = ?, finished_at = ? "+
		"WHERE id = ? AND state = 'reserved' AND reserved_by = ?", reason, now.UnixMilli(), id, token)
	return n == 1, err
}

const columns = "id, queue, job, payload, state, attempts, max_attempts, available_at, reserved_by, last_error"

func scanJob(scan func(...any) error) (Job, error) {
	var job Job
	var payload string
	var available int64
	var token, lastError sql.NullString
	err := scan(&job.ID, &job.Queue, &job.Name, &payload, &job.State, &job.Attempts, &job.MaxAttempts, &available, &token, &lastError)
	job.Payload, job.AvailableAt, job.Token, job.LastError = []byte(payload), time.UnixMilli(available), token.String, lastError.String
	return job, err
}

func (s SQL) Get(ctx context.Context, id int64) (Job, error) {
	job, err := scanJob(s.DB.QueryRowContext(ctx, s.bind("SELECT "+columns+" FROM {table} WHERE id = ?"), id).Scan)
	if err == sql.ErrNoRows {
		return Job{}, ErrNotFound
	}
	return job, err
}

func (s SQL) Failed(ctx context.Context, queue string) ([]Job, error) {
	query, args := "SELECT "+columns+" FROM {table} WHERE state = 'failed'", []any{}
	if queue != "" {
		query, args = query+" AND queue = ?", append(args, queue)
	}
	rows, err := s.DB.QueryContext(ctx, s.bind(query+" ORDER BY id"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Job
	for rows.Next() {
		job, err := scanJob(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, job)
	}
	return out, rows.Err()
}

func (s SQL) Requeue(ctx context.Context, id int64, now time.Time) (bool, error) {
	n, err := s.exec(ctx, "UPDATE {table} SET state = 'pending', attempts = 0, available_at = ?, last_error = NULL, finished_at = NULL "+
		"WHERE id = ? AND state = 'failed'", now.UnixMilli(), id)
	return n == 1, err
}

func (s SQL) PurgeFailed(ctx context.Context, queue string) (int64, error) {
	if queue == "" {
		return s.exec(ctx, "DELETE FROM {table} WHERE state = 'failed'")
	}
	return s.exec(ctx, "DELETE FROM {table} WHERE state = 'failed' AND queue = ?", queue)
}
