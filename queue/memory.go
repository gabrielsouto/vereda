package queue

import (
	"context"
	"slices"
	"sync"
	"time"
)

// Memory guarda os jobs no processo, para testes e filas locais.
type Memory struct {
	mu     sync.Mutex
	jobs   []*memoryJob
	nextID int64
}

type memoryJob struct {
	Job
	reservedUntil time.Time
	finishedAt    time.Time
}

func (m *Memory) find(id int64) *memoryJob {
	for _, j := range m.jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

func (m *Memory) Push(_ context.Context, job Job) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	job.ID = m.nextID
	job.State = Pending
	m.jobs = append(m.jobs, &memoryJob{Job: job})
	return job.ID, nil
}

func (m *Memory) Reserve(_ context.Context, queue, token string, now time.Time, lease time.Duration) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var candidates []*memoryJob
	for _, j := range m.jobs {
		if j.Queue != queue {
			continue
		}
		expired := j.State == Reserved && !j.reservedUntil.After(now)
		if expired && j.Attempts >= j.MaxAttempts {
			j.State, j.LastError, j.Token, j.finishedAt = Failed, "reserva expirada sem confirmação", "", now
			continue
		}
		if j.State == Pending && !j.AvailableAt.After(now) || expired {
			candidates = append(candidates, j)
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	slices.SortStableFunc(candidates, func(a, b *memoryJob) int {
		if c := a.AvailableAt.Compare(b.AvailableAt); c != 0 {
			return c
		}
		return int(a.ID - b.ID)
	})
	j := candidates[0]
	j.State, j.Token, j.reservedUntil = Reserved, token, now.Add(lease)
	j.Attempts++
	copy := j.Job
	return &copy, nil
}

func (m *Memory) owned(id int64, token string) *memoryJob {
	j := m.find(id)
	if j == nil || j.State != Reserved || j.Token != token {
		return nil
	}
	return j
}

func (m *Memory) Ack(_ context.Context, id int64, token string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.owned(id, token)
	if j == nil {
		return false, nil
	}
	j.State, j.Token, j.finishedAt = Done, "", now
	return true, nil
}

func (m *Memory) Retry(_ context.Context, id int64, token string, availableAt time.Time, reason string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.owned(id, token)
	if j == nil {
		return false, nil
	}
	j.State, j.Token, j.AvailableAt, j.LastError = Pending, "", availableAt, reason
	return true, nil
}

func (m *Memory) Fail(_ context.Context, id int64, token string, now time.Time, reason string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.owned(id, token)
	if j == nil {
		return false, nil
	}
	j.State, j.Token, j.LastError, j.finishedAt = Failed, "", reason, now
	return true, nil
}

func (m *Memory) Get(_ context.Context, id int64) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j := m.find(id); j != nil {
		return j.Job, nil
	}
	return Job{}, ErrNotFound
}

func (m *Memory) Failed(_ context.Context, queue string) ([]Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Job
	for _, j := range m.jobs {
		if j.State == Failed && (queue == "" || j.Queue == queue) {
			out = append(out, j.Job)
		}
	}
	return out, nil
}

func (m *Memory) Requeue(_ context.Context, id int64, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.find(id)
	if j == nil || j.State != Failed {
		return false, nil
	}
	j.State, j.Attempts, j.AvailableAt, j.LastError = Pending, 0, now, ""
	return true, nil
}

func (m *Memory) PurgeFailed(_ context.Context, queue string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	before := len(m.jobs)
	m.jobs = slices.DeleteFunc(m.jobs, func(j *memoryJob) bool { return j.State == Failed && (queue == "" || j.Queue == queue) })
	return int64(before - len(m.jobs)), nil
}
