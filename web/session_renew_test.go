package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/cache"
	"github.com/gabrielsouto/vereda/web"
)

func TestRenovacaoArquivoEntreProcessos(t *testing.T) {
	const folderKey = "VEREDA_MOVIMENTO_SESSAO_DIR"
	const targetKey = "VEREDA_MOVIMENTO_SESSAO_DESTINO"
	if dir := os.Getenv(folderKey); dir != "" {
		file := cache.File{Dir: dir, Private: true}
		moved, err := file.Move(t.Context(), "old", os.Getenv(targetKey))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("transferida=%t\n", moved)
		return
	}
	dir := t.TempDir()
	file := cache.File{Dir: dir, Private: true}
	if err := file.Set(t.Context(), "old", []byte("pauta"), time.Minute); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var winners []string
	for _, target := range []string{"a", "b", "c", "d"} {
		wg.Go(func() {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRenovacaoArquivoEntreProcessos$")
			cmd.Env = append(os.Environ(), folderKey+"="+dir, targetKey+"="+target)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("processo %s: %v, %s", target, err, out)
				return
			}
			if strings.Contains(string(out), "transferida=true") {
				mu.Lock()
				winners = append(winners, target)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(winners) != 1 {
		t.Fatalf("deveria haver um único processo vencedor: %v", winners)
	}
	if value, found, err := file.Get(t.Context(), winners[0]); err != nil || !found || string(value) != "pauta" {
		t.Fatalf("entrada do vencedor: %q, %t, %v", value, found, err)
	}
}

func TestRenovacaoConcorrenteTemUmVencedor(t *testing.T) {
	for _, engine := range []string{"memory", "cache", "file"} {
		t.Run(engine, func(t *testing.T) {
			store := renewalStore(t, engine)
			s := web.ServerSession[int]{Name: "test-session", Store: store}
			if err := store.Put(t.Context(), "old", 7, time.Now().Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			var results []*http.Cookie
			var mu sync.Mutex
			for range 8 {
				wg.Go(func() {
					res := httptest.NewRecorder()
					ok, err := s.Renew(res, renewalRequest(t, "old"))
					cookies := res.Result().Cookies()
					if err != nil || (ok && len(cookies) != 1) || (!ok && len(cookies) != 0) {
						t.Errorf("renovação: %t, %v, %v", ok, err, cookies)
						return
					}
					mu.Lock()
					results = append(results, cookies...)
					mu.Unlock()
				})
			}
			wg.Wait()
			if len(results) != 1 || results[0].Value == "old" {
				t.Fatalf("deveria haver um único ID novo: %v", results)
			}
			if _, ok, err := store.Get(t.Context(), "old"); ok || err != nil {
				t.Fatalf("sessão antiga: %t, %v", ok, err)
			}
			if n, ok, err := store.Get(t.Context(), results[0].Value); n != 7 || !ok || err != nil {
				t.Fatalf("sessão nova: %d, %t, %v", n, ok, err)
			}
		})
	}
}

func renewalStore(t *testing.T, engine string) web.SessionStore[int] {
	t.Helper()
	if engine == "memory" {
		return &web.MemorySessionStore[int]{}
	}
	var backend cache.Store = &cache.Memory{}
	if engine == "file" {
		backend = cache.File{Dir: t.TempDir(), Private: true}
	}
	store, err := web.NewCacheSessionStore[int](backend, engine)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func renewalRequest(t *testing.T, id string) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://example.test/cms", nil)
	r.AddCookie(&http.Cookie{Name: "test-session", Value: id})
	return r
}

func TestCookieDaSessaoEmiteELimpaComMesmoEscopo(t *testing.T) {
	store := &web.MemorySessionStore[int]{}
	httpOnly := false
	s := web.ServerSession[int]{Name: "test-session", Store: store, Secure: true, Cookie: web.SessionCookieOptions{
		Path: "/cms", Domain: "example.test", HTTPOnly: &httpOnly, SameSite: http.SameSiteNoneMode, Lifetime: time.Minute, Partitioned: true,
	}}
	res := httptest.NewRecorder()
	if err := s.Write(res, httptest.NewRequest(http.MethodPost, "https://example.test/", nil), 7); err != nil {
		t.Fatal(err)
	}
	c := res.Result().Cookies()[0]
	if c.Path != "/cms" || c.Domain != "example.test" || c.HttpOnly || !c.Secure || !c.Partitioned || c.SameSite != http.SameSiteNoneMode ||
		c.MaxAge != 60 || !c.Expires.After(time.Now()) {
		t.Fatalf("emissão: %v", c)
	}
	res = httptest.NewRecorder()
	if err := s.Clear(res, renewalRequest(t, c.Value)); err != nil {
		t.Fatal(err)
	}
	deleted := res.Result().Cookies()[0]
	if deleted.Path != c.Path || deleted.Domain != c.Domain || !deleted.Partitioned || deleted.MaxAge != -1 || !deleted.Expires.Before(time.Now()) {
		t.Fatalf("remoção: %v", deleted)
	}
	if ok, err := s.Renew(httptest.NewRecorder(), renewalRequest(t, c.Value)); ok || err != nil {
		t.Fatalf("renovação revogada: %t, %v", ok, err)
	}
	s.Secure = false
	if err := s.ValidateCookie(); err == nil {
		t.Fatal("SameSite=None sem Secure deveria ser inválido")
	}
}

func TestRenovacaoPreservaExpiracaoDoCache(t *testing.T) {
	now := time.Now()
	backend := &cache.Memory{Now: func() time.Time { return now }}
	store, err := web.NewCacheSessionStore[int](backend, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put(t.Context(), "old", 7, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	s := web.ServerSession[int]{Name: "test-session", Store: store, MaxAge: 8 * time.Hour}
	now = now.Add(30 * time.Second)
	res := httptest.NewRecorder()
	if ok, err := s.Renew(res, renewalRequest(t, "old")); !ok || err != nil {
		t.Fatalf("renovar: %t, %v", ok, err)
	}
	now = now.Add(31 * time.Second)
	if _, ok, err := store.Get(t.Context(), res.Result().Cookies()[0].Value); ok || err != nil {
		t.Fatalf("o prazo original expirou: %t, %v", ok, err)
	}
}
