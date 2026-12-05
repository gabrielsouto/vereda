package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// engineStores monta os backends equivalentes aos engines do Cake. APCu é a
// memória compartilhada pelo processo: em Go é o próprio Memory, visível a
// todas as goroutines. Redis e Memcached entram com VEREDA_REDIS_URL e
// VEREDA_MEMCACHED (host:porta).
func engineStores(t *testing.T) map[string]Store {
	t.Helper()
	stores := map[string]Store{
		"memory": &Memory{},
		"apcu":   &Memory{},
		"file":   File{Dir: t.TempDir()},
		"null":   Null{},
	}
	if url := os.Getenv("VEREDA_REDIS_URL"); url != "" {
		r, err := OpenRedis(t.Context(), url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close() })
		stores["redis"] = r
	}
	if server := os.Getenv("VEREDA_MEMCACHED"); server != "" {
		m, err := OpenMemcached(server)
		if err != nil {
			t.Fatal(err)
		}
		stores["memcached"] = m
	}
	return stores
}

// outcome converte o resultado de cada passo na forma do relatório PHP:
// false para recusa ou contador ausente, "error" para operação recusada.
func outcome(value any, err error) any {
	switch {
	case errors.Is(err, ErrMiss):
		return false
	case err != nil:
		return "error"
	}
	return value
}

func readString(ctx context.Context, c *Cache, key string) any {
	// Os valores do roteiro são textos ou contadores inteiros.
	var text string
	if found, err := c.Read(ctx, key, &text); err == nil {
		if !found {
			return nil
		}
		return text
	}
	var n int64
	if found, err := c.Read(ctx, key, &n); err == nil && found {
		return n
	}
	return nil
}

// engineScenario é o mesmo roteiro de cache-engines-fixture.php.
func engineScenario(t *testing.T, store Store, prefix string) (map[string]any, func() map[string]any) {
	ctx := t.Context()
	main := &Cache{Name: "main", Store: store, Prefix: prefix + "main_", Duration: time.Hour}
	grouped := &Cache{Name: "grouped", Store: store, Prefix: prefix + "grouped_", Duration: time.Hour, Groups: []string{"g"}}
	short := &Cache{Name: "short", Store: store, Prefix: prefix + "short_", Duration: time.Second}
	r := map[string]any{}
	r["write"] = outcome(true, main.Write(ctx, "a", "x"))
	r["read"] = readString(ctx, main, "a")
	r["add_existing"] = outcome(main.Add(ctx, "a", "y"))
	r["add_new"] = outcome(main.Add(ctx, "b", "z"))
	r["read_after_add"] = readString(ctx, main, "a")
	many, _ := ReadMany[string](ctx, main, []string{"a", "b", "c"})
	found := []any{}
	for _, key := range []string{"a", "b", "c"} {
		if _, ok := many[key]; ok {
			found = append(found, key)
		}
	}
	r["read_many"] = found
	r["increment_new"] = outcome(main.Increment(ctx, "n", 1))
	r["increment_5"] = outcome(main.Increment(ctx, "n", 5))
	r["decrement_2"] = outcome(main.Decrement(ctx, "n", 2))
	r["read_counter"] = readString(ctx, main, "n")
	_ = main.Write(ctx, "m", 3)
	r["decrement_below_zero"] = outcome(main.Decrement(ctx, "m", 5))
	r["delete_many"] = outcome(true, main.DeleteMany(ctx, []string{"a", "b"}))
	r["read_deleted"] = readString(ctx, main, "a")
	r["read_missing"] = readString(ctx, main, "nunca")
	_ = grouped.Write(ctx, "k", "v")
	r["group_before"] = readString(ctx, grouped, "k")
	_ = grouped.ClearGroup(ctx, "g")
	r["group_after"] = readString(ctx, grouped, "k")
	_ = main.Write(ctx, "c", "v")
	r["clear"] = outcome(true, main.Clear(ctx))
	r["read_cleared"] = readString(ctx, main, "c")
	_ = short.Write(ctx, "e", "v")
	r["expire_before"] = readString(ctx, short, "e")
	return r, func() map[string]any {
		r["expire_after"] = readString(ctx, short, "e")
		_ = main.Clear(ctx)
		_ = short.Clear(ctx)
		_ = grouped.Clear(ctx)
		return r
	}
}

// normalize passa o relatório por JSON, para comparar com o do PHP.
func normalize(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEnginesComoCake(t *testing.T) {
	stores := engineStores(t)
	prefix := fmt.Sprintf("paridade_%d_", time.Now().UnixNano())
	finish := map[string]func() map[string]any{}
	for name, store := range stores {
		_, done := engineScenario(t, store, prefix)
		finish[name] = done
	}
	time.Sleep(3 * time.Second)
	report := map[string]any{}
	for name, done := range finish {
		report[name] = done()
	}
	got := normalize(t, report).(map[string]any)

	path := os.Getenv("VEREDA_CAKE_CACHE_FIXTURE")
	if path == "" {
		// Sem a referência, confere o roteiro esperado do motor em memória.
		memory := got["memory"].(map[string]any)
		if memory["increment_new"] != float64(1) || memory["read_counter"] != float64(4) ||
			memory["add_existing"] != false || memory["expire_after"] != nil || memory["group_after"] != nil {
			t.Fatalf("memória: %v", memory)
		}
		if f := got["file"].(map[string]any); f["increment_new"] != "error" {
			t.Fatalf("arquivo deveria recusar incremento como o FileEngine: %v", f)
		}
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string]map[string]any
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	// Diferença deliberada: o MemcachedEngine.clear() do Cake lista as chaves
	// com Memcached::getAllKeys(), que no memcached 1.6 devolve uma lista
	// incompleta; ele informa sucesso e deixa a chave. O Vereda lista com
	// "lru_crawler metadump all" e remove de fato.
	known := map[string]bool{"memcached.read_cleared": true}
	for name, steps := range expected {
		goSteps, ok := got[name].(map[string]any)
		if !ok {
			t.Errorf("%s: backend não configurado no Go", name)
			continue
		}
		var diff []string
		for step, want := range steps {
			if !known[name+"."+step] && !reflect.DeepEqual(goSteps[step], want) {
				diff = append(diff, fmt.Sprintf("%s: Go %v, CakePHP %v", step, goSteps[step], want))
			}
		}
		if len(diff) > 0 {
			t.Errorf("%s:\n  %s", name, strings.Join(diff, "\n  "))
		}
	}
}

// TestContadorConcorrente confere que Increment e Add são atômicos em cada
// backend que os oferece, com duas conexões distintas para Redis e Memcached
// (o alcance compartilhado entre processos).
func TestContadorConcorrente(t *testing.T) {
	ctx := t.Context()
	for name, store := range engineStores(t) {
		if _, ok := store.(Counter); !ok || name == "null" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			prefix := fmt.Sprintf("concorrente_%d_", time.Now().UnixNano())
			c := &Cache{Name: name, Store: store, Prefix: prefix, Duration: time.Minute}
			if name == "memcached" {
				_ = c.Write(ctx, "n", 0) // o Memcached não cria o contador
			}
			const workers, steps = 8, 25
			var wg sync.WaitGroup
			var mu sync.Mutex
			added := 0
			for range workers {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for range steps {
						if _, err := c.Increment(ctx, "n", 1); err != nil {
							t.Error(err)
							return
						}
					}
					if ok, err := c.Add(ctx, "unico", "x"); err == nil && ok {
						mu.Lock()
						added++
						mu.Unlock()
					}
				}()
			}
			wg.Wait()
			var n int64
			if _, err := c.Read(ctx, "n", &n); err != nil || n != workers*steps {
				t.Fatalf("contador %d (%v), esperado %d", n, err, workers*steps)
			}
			if added != 1 {
				t.Fatalf("add gravou %d vezes, esperado 1", added)
			}
			_ = c.Clear(ctx)
		})
	}
}

// TestConnectFallback usa o backend reserva quando o principal não conecta,
// como a opção fallback do Cake.
func TestConnectFallback(t *testing.T) {
	var reported error
	fallback := &Memory{}
	store, err := Connect(t.Context(), func(ctx context.Context) (Store, error) {
		return OpenRedis(ctx, "redis://127.0.0.1:1/0")
	}, fallback, func(err error) { reported = err })
	if err != nil || store != fallback || reported == nil {
		t.Fatalf("store %T err %v reported %v", store, err, reported)
	}
	if _, err := Connect(t.Context(), func(ctx context.Context) (Store, error) {
		return OpenRedis(ctx, "redis://127.0.0.1:1/0")
	}, nil, nil); err == nil {
		t.Fatal("sem fallback a falha deveria voltar")
	}
}
