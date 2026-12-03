package cache_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/cache"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time          { return c.now }
func (c *clock) advance(d time.Duration) { c.now = c.now.Add(d) }

type entry struct {
	ID     int64
	Title  string
	Hidden string `json:"-"` // gob preserva campos exportados fora do JSON
}

func stores(t *testing.T, c *clock) map[string]cache.Store {
	return map[string]cache.Store{
		"memória": &cache.Memory{Now: c.Now},
		"arquivo": cache.File{Dir: t.TempDir(), Now: c.Now},
	}
}

func TestMissHitExpiracaoEGrupo(t *testing.T) {
	for name, store := range stores(t, &clock{}) {
		t.Run(name, func(t *testing.T) {
			ctx, trace := cache.WithTrace(t.Context())
			c := &clock{now: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
			switch s := store.(type) {
			case *cache.Memory:
				s.Now = c.Now
			case cache.File:
				s.Now = c.Now
				store = s
			}
			catalog := &cache.Cache{Name: "catalog", Store: store, Prefix: "cms_", Duration: time.Minute, Groups: []string{"articles"}}
			other := &cache.Cache{Name: "users", Store: store, Prefix: "users_"}
			loads := 0
			load := func(context.Context) ([]entry, error) {
				loads++
				return []entry{{ID: 1, Title: "Primeira pauta", Hidden: "slug"}}, nil
			}
			get := func(c *cache.Cache, key string) []entry {
				t.Helper()
				v, err := cache.Remember(ctx, c, key, load)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
			if got := get(catalog, "all"); got[0].Hidden != "slug" {
				t.Fatalf("o valor deveria sobreviver inteiro: %+v", got)
			}
			get(catalog, "all")
			get(catalog, "lia")
			get(other, "all")
			if loads != 3 {
				t.Fatalf("esperava 3 cargas (miss, hit, miss, miss), recebi %d", loads)
			}
			if err := catalog.ClearGroup(ctx, "articles"); err != nil {
				t.Fatal(err)
			}
			get(catalog, "all")
			get(catalog, "lia")
			get(other, "all")
			if loads != 5 {
				t.Fatalf("o grupo deveria invalidar as duas chaves e preservar a outra configuração: %d cargas", loads)
			}
			c.advance(time.Minute)
			get(catalog, "all")
			if loads != 6 {
				t.Fatalf("a chave deveria expirar com a duração: %d cargas", loads)
			}
			var hits []bool
			for _, l := range trace.Lookups() {
				hits = append(hits, l.Hit)
			}
			want := []bool{false, true, false, false, false, false, true, false}
			if !reflect.DeepEqual(hits, want) {
				t.Fatalf("trace %v, esperava %v", trace.Lookups(), want)
			}
			if err := catalog.Delete(ctx, "lia"); err != nil {
				t.Fatal(err)
			}
			var v []entry
			if found, err := catalog.Read(ctx, "lia", &v); found || err != nil {
				t.Fatalf("lia deveria ter sido removida (%v)", err)
			}
			if err := catalog.Clear(ctx); err != nil {
				t.Fatal(err)
			}
			if found, _ := other.Read(ctx, "all", &v); !found {
				t.Fatal("Clear de uma configuração não pode apagar outra com prefixo diferente")
			}
		})
	}
}

func TestErrosNaoSaoGravados(t *testing.T) {
	ctx := t.Context()
	c := &cache.Cache{Name: "catalog", Store: &cache.Memory{}}
	failure := errors.New("banco indisponível")
	if _, err := cache.Remember(ctx, c, "all", func(context.Context) (int, error) { return 0, failure }); !errors.Is(err, failure) {
		t.Fatalf("erro esperado, recebi %v", err)
	}
	if v, err := cache.Remember(ctx, c, "all", func(context.Context) (int, error) { return 7, nil }); v != 7 || err != nil {
		t.Fatalf("a falha não deveria ter sido guardada: %v %v", v, err)
	}
	for _, key := range []string{"", "../fora", "com espaço", strings.Repeat("a", 181)} {
		if err := c.Write(ctx, key, 1); err == nil {
			t.Errorf("chave %q deveria ser recusada", key)
		}
	}
	if err := c.ClearGroup(ctx, "articles"); err == nil {
		t.Error("grupo não declarado deveria falhar")
	}
	if _, err := (&cache.Cache{}).Read(ctx, "x", new(int)); err == nil {
		t.Error("configuração sem backend deveria falhar")
	}
}

func TestRegistroLimpaGrupoEmTodasAsConfiguracoes(t *testing.T) {
	ctx := t.Context()
	store := &cache.Memory{}
	var r cache.Registry
	for _, c := range []*cache.Cache{
		{Name: "catalog", Store: store, Prefix: "a_", Groups: []string{"articles"}},
		{Name: "feed", Store: store, Prefix: "b_", Groups: []string{"articles", "users"}},
		{Name: "users", Store: store, Prefix: "c_", Groups: []string{"users"}},
	} {
		if err := r.Add(c); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Add(&cache.Cache{Name: "catalog", Store: store}); err == nil {
		t.Fatal("nome repetido deveria falhar")
	}
	cleared, err := r.ClearGroup(ctx, "articles")
	if err != nil || !reflect.DeepEqual(cleared, []string{"catalog", "feed"}) {
		t.Fatalf("configurações afetadas %v (%v)", cleared, err)
	}
	if _, err := r.ClearGroup(ctx, "tags"); err == nil {
		t.Fatal("grupo sem configuração deveria falhar")
	}
	if c, ok := r.Get("users"); !ok || c.Prefix != "c_" {
		t.Fatal("Get deveria devolver a configuração registrada")
	}
}

// Dois processos usam a mesma pasta: o segundo encontra o valor gravado pelo
// primeiro e enxerga a invalidação de grupo feita por um terceiro.
func TestArquivoCompartilhadoEntreProcessos(t *testing.T) {
	if testing.Short() {
		t.Skip("inicia processos filhos")
	}
	dir := t.TempDir()
	run := func(action string) string {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestProcessoFilho$")
		cmd.Env = append(os.Environ(), "VEREDA_CACHE_CHILD="+action, "VEREDA_CACHE_DIR="+dir)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", action, err, out)
		}
		return strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	}
	for _, step := range []struct{ action, want string }{
		{"remember", "miss"}, {"remember", "hit"}, {"clear", "cleared"}, {"remember", "miss"}, {"remember", "hit"},
	} {
		if got := run(step.action); got != step.want {
			t.Fatalf("%s: recebi %q, esperava %q", step.action, got, step.want)
		}
	}
}

func TestProcessoFilho(t *testing.T) {
	action := os.Getenv("VEREDA_CACHE_CHILD")
	if action == "" {
		t.Skip("executado só como processo filho")
	}
	ctx, trace := cache.WithTrace(context.Background())
	c := &cache.Cache{Name: "catalog", Store: cache.File{Dir: os.Getenv("VEREDA_CACHE_DIR")}, Prefix: "cms_", Groups: []string{"articles"}}
	switch action {
	case "remember":
		if _, err := cache.Remember(ctx, c, "all", func(context.Context) ([]entry, error) {
			return []entry{{ID: 1, Title: "Primeira pauta"}}, nil
		}); err != nil {
			t.Fatal(err)
		}
		if trace.Lookups()[0].Hit {
			fmt.Println("hit")
		} else {
			fmt.Println("miss")
		}
	case "clear":
		if err := c.ClearGroup(ctx, "articles"); err != nil {
			t.Fatal(err)
		}
		fmt.Println("cleared")
	}
}
