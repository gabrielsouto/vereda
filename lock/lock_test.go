package lock_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/lock"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func TestTitularExpiracaoENovaAquisicao(t *testing.T) {
	ctx := t.Context()
	c := &clock{now: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
	locks := &lock.Locker{Engine: &lock.Memory{Now: c.Now}, Prefix: "cms_"}

	first, err := locks.Acquire(ctx, "relatório diário", time.Minute)
	if err != nil || first == nil {
		t.Fatalf("primeira aquisição: %v %v", first, err)
	}
	if second, err := locks.Acquire(ctx, "relatório diário", time.Minute); second != nil || err != nil {
		t.Fatalf("o recurso deveria estar ocupado: %v %v", second, err)
	}
	if ok, _ := locks.Claim("relatório diário", strings.Repeat("0", 32)).Release(ctx); ok {
		t.Fatal("um token alheio não pode liberar o lock")
	}
	if held, _ := locks.IsLocked(ctx, "relatório diário"); !held {
		t.Fatal("o lock deveria continuar com o titular")
	}

	c.advance(time.Minute)
	if held, _ := locks.IsLocked(ctx, "relatório diário"); held {
		t.Fatal("o lock deveria ter vencido")
	}
	if ok, _ := first.Refresh(ctx, 0); ok {
		t.Fatal("renovar um lock vencido deveria falhar")
	}
	next, err := locks.Acquire(ctx, "relatório diário", time.Minute)
	if err != nil || next == nil {
		t.Fatalf("a expiração deveria permitir nova aquisição: %v", err)
	}
	if ok, _ := first.Release(ctx); ok {
		t.Fatal("o titular anterior não pode liberar a nova aquisição")
	}
	if ok, _ := locks.Claim("relatório diário", next.Token).Refresh(ctx, 2*time.Minute); !ok {
		t.Fatal("o token do titular deveria renovar em outro processo")
	}
	c.advance(90 * time.Second)
	if ok, err := next.Release(ctx); !ok || err != nil {
		t.Fatalf("o titular renovado deveria liberar: %v", err)
	}
	if ok, _ := next.Release(ctx); ok {
		t.Fatal("a segunda liberação deveria devolver false")
	}
}

func TestEsperaComLimiteESincronizado(t *testing.T) {
	ctx := t.Context()
	locks := &lock.Locker{Engine: &lock.Memory{}, Retry: 5 * time.Millisecond}
	holder, err := locks.Acquire(ctx, "fila", time.Minute)
	if err != nil || holder == nil {
		t.Fatal(err)
	}
	start := time.Now()
	if waited, err := locks.AcquireWait(ctx, "fila", time.Minute, 50*time.Millisecond); waited != nil || err != nil {
		t.Fatalf("a espera deveria terminar sem o lock: %v %v", waited, err)
	}
	if elapsed := time.Since(start); elapsed < 50*time.Millisecond || elapsed > time.Second {
		t.Fatalf("a espera deveria respeitar o limite, durou %v", elapsed)
	}
	go func() {
		time.Sleep(30 * time.Millisecond)
		holder.Release(context.Background())
	}()
	if waited, err := locks.AcquireWait(ctx, "fila", time.Minute, time.Second); waited == nil || err != nil {
		t.Fatalf("a espera deveria obter o lock liberado: %v", err)
	} else {
		waited.Release(ctx)
	}

	var running, peak, done atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ran, err := locks.Synchronized(ctx, "fila", time.Minute, time.Second, func(context.Context) error {
				n := running.Add(1)
				for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
				}
				time.Sleep(2 * time.Millisecond)
				running.Add(-1)
				return nil
			})
			if ran && err == nil {
				done.Add(1)
			}
		}()
	}
	wg.Wait()
	if peak.Load() != 1 || done.Load() != 8 {
		t.Fatalf("trabalho protegido simultâneo: pico %d, execuções %d", peak.Load(), done.Load())
	}
	failure := errors.New("falha no trabalho")
	if ran, err := locks.Synchronized(ctx, "fila", time.Minute, time.Second, func(context.Context) error { return failure }); !ran || !errors.Is(err, failure) {
		t.Fatalf("o erro do trabalho deveria voltar: %v %v", ran, err)
	}
	if held, _ := locks.IsLocked(ctx, "fila"); held {
		t.Fatal("Synchronized deveria liberar mesmo com erro")
	}
	canceled, cancel := context.WithCancel(ctx)
	other, _ := locks.Acquire(ctx, "fila", time.Minute)
	cancel()
	if _, err := locks.AcquireWait(canceled, "fila", time.Minute, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("o contexto cancelado deveria encerrar a espera: %v", err)
	}
	if err := locks.ForceRelease(ctx, "fila"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := other.Release(ctx); ok {
		t.Fatal("depois de ForceRelease o titular não tem o que liberar")
	}
}

func TestRecursoInvalido(t *testing.T) {
	locks := &lock.Locker{Engine: &lock.Memory{}}
	for _, resource := range []string{"", "   ", strings.Repeat("x", 191)} {
		if _, err := locks.Acquire(t.Context(), resource, 0); !errors.Is(err, lock.ErrInvalidResource) {
			t.Errorf("%q deveria ser recusado: %v", resource, err)
		}
	}
	if _, err := (&lock.Locker{}).Acquire(t.Context(), "x", 0); err == nil {
		t.Error("configuração sem backend deveria falhar")
	}
	acquired, _ := locks.Acquire(t.Context(), "padrão", 0)
	if acquired.TTL != 5*time.Minute {
		t.Errorf("prazo padrão %v", acquired.TTL)
	}
}
