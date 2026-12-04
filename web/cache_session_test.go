package web_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/web"
)

func TestSessaoEmCacheCompartilhado(t *testing.T) {
	now := time.Now()
	clock := func() time.Time { return now }
	file := cache.File{Dir: filepath.Join(t.TempDir(), "sessions"), Now: clock, Private: true}
	newStore := func(backend cache.Store, namespace string) *web.CacheSessionStore[int] {
		t.Helper()
		store, err := web.NewCacheSessionStore[int](backend, namespace)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	first, second := newStore(file, "app"), newStore(file, "app")
	other := newStore(file, "outro aplicativo")
	const id = "identificador/da/sessao"
	ctx := t.Context()
	if err := first.Put(ctx, id, 7, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	assertRead := func(store *web.CacheSessionStore[int], want int, found bool) {
		t.Helper()
		if value, ok, err := store.Get(ctx, id); err != nil || ok != found || value != want {
			t.Fatalf("sessão: %d, %t, %v", value, ok, err)
		}
	}
	assertRead(second, 7, true)
	assertRead(other, 0, false)
	entries, err := filepath.Glob(filepath.Join(file.Dir, "*.cache"))
	if err != nil || len(entries) != 1 || strings.Contains(filepath.Base(entries[0]), "identificador") {
		t.Fatalf("arquivos de sessão: %v, %v", entries, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(entries[0])
		if err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("arquivo de sessão deveria ser privado: %v, %v", info, err)
		}
	}
	now = now.Add(2 * time.Minute)
	assertRead(second, 0, false)
	if err := first.Put(ctx, id, 9, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	assertRead(second, 9, true)
	if err := first.Put(ctx, id, 9, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	assertRead(second, 0, false)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := first.Put(canceled, id, 7, time.Now().Add(time.Minute)); !errors.Is(err, context.Canceled) {
		t.Fatalf("gravação cancelada: %v", err)
	}
	assertRead(second, 0, false)
}

func TestColetaCacheDeSessoesPreservaEntradasAtivas(t *testing.T) {
	ctx := t.Context()
	now := time.Now()
	clock := func() time.Time { return now }
	file := cache.File{Dir: t.TempDir(), Now: clock, Private: true}
	for name, backend := range map[string]cache.Store{"arquivo": file, "memória": &cache.Memory{Now: clock}} {
		t.Run(name, func(t *testing.T) {
			store, err := web.NewCacheSessionStore[int](backend, "app")
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Put(ctx, "vencida", 7, now.Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			if err := store.Put(ctx, "ativa", 9, now.Add(5*time.Minute)); err != nil {
				t.Fatal(err)
			}
			if err := backend.Set(ctx, "outro_cache", []byte("dado"), time.Minute); err != nil {
				t.Fatal(err)
			}
			count, err := store.Purge(ctx, now.Add(2*time.Minute))
			if err != nil || count != 1 {
				t.Fatalf("coleta: %d, %v", count, err)
			}
			if _, found, err := store.Get(ctx, "vencida"); err != nil || found {
				t.Fatalf("a entrada vencida ainda está armazenada: %v, %v", found, err)
			}
			if value, found, err := store.Get(ctx, "ativa"); err != nil || !found || value != 9 {
				t.Fatalf("a entrada ativa foi alterada: %d, %v, %v", value, found, err)
			}
			if _, found, err := backend.Get(ctx, "outro_cache"); err != nil || !found {
				t.Fatalf("uma entrada alheia à sessão foi removida: %v, %v", found, err)
			}
		})
	}
}
