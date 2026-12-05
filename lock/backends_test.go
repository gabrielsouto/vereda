package lock

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// enginePairs monta, para cada backend, dois Lockers com conexões ou
// instâncias próprias, no papel de dois processos. Redis e Memcached entram
// com VEREDA_REDIS_URL e VEREDA_MEMCACHED (host:porta).
func enginePairs(t *testing.T) map[string][2]*Locker {
	t.Helper()
	dir := t.TempDir()
	pair := func(open func() Engine) [2]*Locker {
		return [2]*Locker{{Engine: open(), Prefix: "lock_"}, {Engine: open(), Prefix: "lock_"}}
	}
	pairs := map[string][2]*Locker{
		"file": pair(func() Engine { return &File{Dir: dir} }),
		"null": pair(func() Engine { return Null{} }),
	}
	if url := os.Getenv("VEREDA_REDIS_URL"); url != "" {
		pairs["redis"] = pair(func() Engine {
			r, err := OpenRedis(t.Context(), url)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { r.Client.Close() })
			return r
		})
	}
	if server := os.Getenv("VEREDA_MEMCACHED"); server != "" {
		pairs["memcached"] = pair(func() Engine {
			m, err := OpenMemcached(server)
			if err != nil {
				t.Fatal(err)
			}
			return m
		})
	}
	return pairs
}

// checker devolve funções que falham o teste no erro e repassam o valor.
func checker(t *testing.T) (func(bool, error) bool, func(*Acquired, error) *Acquired) {
	return func(v bool, err error) bool {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			return v
		}, func(v *Acquired, err error) *Acquired {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
}

// lockScenario é o mesmo roteiro de lock-engines-fixture.php.
func lockScenario(t *testing.T, a, b *Locker, resource string) (map[string]any, func() map[string]any) {
	ctx := t.Context()
	ok, acq := checker(t)
	r := map[string]any{}
	held := acq(a.Acquire(ctx, resource, 30*time.Second))
	r["acquire"] = held != nil
	r["acquire_other"] = acq(b.Acquire(ctx, resource, 30*time.Second)) != nil
	r["is_locked"] = ok(b.IsLocked(ctx, resource))
	r["release_foreign"] = ok(b.Claim(resource, strings.Repeat("0", 32)).Release(ctx))
	r["refresh"] = ok(held.Refresh(ctx, 30*time.Second))
	r["release"] = ok(held.Release(ctx))
	r["is_locked_after"] = ok(b.IsLocked(ctx, resource))
	again := a.Claim(resource, held.Token)
	r["release_again"] = ok(again.Release(ctx))

	held = acq(a.Acquire(ctx, resource, 30*time.Second))
	r["wait_short"] = acq(b.AcquireWait(ctx, resource, 30*time.Second, time.Second)) != nil
	ok(held.Release(ctx))
	other := acq(b.AcquireWait(ctx, resource, 30*time.Second, time.Second))
	r["wait_after_release"] = other != nil
	if other != nil {
		ok(other.Release(ctx))
	}

	held = acq(a.Acquire(ctx, resource, 30*time.Second))
	r["force_release"] = b.ForceRelease(ctx, resource) == nil
	r["is_locked_forced"] = ok(b.IsLocked(ctx, resource))
	c := acq(b.Acquire(ctx, resource, 30*time.Second))
	r["acquire_after_force"] = c != nil
	r["refresh_after_force"] = ok(held.Refresh(ctx, 30*time.Second))
	r["release_after_force"] = ok(held.Release(ctx))
	if c != nil {
		ok(c.Release(ctx))
	}
	_ = b.ForceRelease(ctx, resource)

	short := acq(a.Acquire(ctx, resource, time.Second))
	return r, func() map[string]any {
		r["is_locked_expired"] = ok(b.IsLocked(ctx, resource))
		taken := acq(b.Acquire(ctx, resource, 30*time.Second))
		r["acquire_expired"] = taken != nil
		r["refresh_lost"] = ok(short.Refresh(ctx, 30*time.Second))
		r["release_lost"] = ok(short.Release(ctx))
		r["is_locked_taken"] = ok(b.IsLocked(ctx, resource))
		r["release_taken"] = taken != nil && ok(taken.Release(ctx))
		_ = b.ForceRelease(ctx, resource)
		return r
	}
}

// Diferenças conhecidas em relação ao CakePHP 5.4.5, por backend e passo.
func knownLockDiffs() map[string]string {
	known := map[string]string{
		// O FileLockEngine perde a exclusividade depois da primeira
		// liberação no processo: uma nova aquisição do mesmo recurso deixa
		// um segundo titular entrar e isLocked passa a responder false. O
		// Vereda mantém a exclusividade.
		"file.wait_short":        "o Cake deixa o segundo titular entrar",
		"file.is_locked_expired": "o Cake não vê mais o lock do titular",
	}
	if runtime.GOOS == "windows" {
		// No Windows o arquivo aberto pelo titular não pode ser removido:
		// o lock vencido só passa adiante quando o titular solta.
		for _, step := range []string{"force_release", "is_locked_forced", "acquire_after_force", "refresh_after_force", "release_after_force", "is_locked_expired", "acquire_expired", "refresh_lost", "release_lost", "is_locked_taken", "release_taken"} {
			known["file."+step] = "no Windows o lock continua com o processo que mantém o arquivo aberto"
		}
	}
	return known
}

func TestBackendsComoCake(t *testing.T) {
	resource := fmt.Sprintf("paridade %d", time.Now().UnixNano())
	finish := map[string]func() map[string]any{}
	for name, p := range enginePairs(t) {
		_, done := lockScenario(t, p[0], p[1], resource)
		finish[name] = done
	}
	time.Sleep(3 * time.Second)
	got := map[string]map[string]any{}
	for name, done := range finish {
		got[name] = done()
	}

	path := os.Getenv("VEREDA_CAKE_LOCK_FIXTURE")
	if path == "" {
		// Sem a referência, confere o essencial do arquivo e do nulo.
		f := got["file"]
		for step, want := range map[string]any{"acquire_other": false, "is_locked": true, "release_foreign": false,
			"release": true, "release_again": false, "wait_short": false, "wait_after_release": true,
			"refresh_after_force": false, "release_after_force": false} {
			if _, platform := knownLockDiffs()["file."+step]; platform {
				continue
			}
			if f[step] != want {
				t.Errorf("file.%s: %v, esperado %v", step, f[step], want)
			}
		}
		if n := got["null"]; n["acquire_other"] != true || n["is_locked"] != false {
			t.Errorf("null: %v", n)
		}
		return
	}
	var expected map[string]map[string]any
	if err := json.Unmarshal(mustRead(t, path), &expected); err != nil {
		t.Fatal(err)
	}
	known := knownLockDiffs()
	t.Logf("file no Go: %v", got["file"])
	for name, steps := range expected {
		goSteps, ok := got[name]
		if !ok {
			t.Errorf("%s: backend não configurado no Go", name)
			continue
		}
		var diff []string
		for step, want := range steps {
			if _, skip := known[name+"."+step]; !skip && !reflect.DeepEqual(goSteps[step], want) {
				diff = append(diff, fmt.Sprintf("%s: Go %v, CakePHP %v", step, goSteps[step], want))
			}
		}
		if len(diff) > 0 {
			t.Errorf("%s:\n  %s", name, strings.Join(diff, "\n  "))
		}
	}
}

// TestLockEntreGoECake disputa o mesmo lock no Redis e no Memcached com um
// processo CakePHP real: VEREDA_CAKE_LOCK_DOCKER traz o comando que executa
// lock-engines-fixture.php (por exemplo "docker run --rm -i ... php
// /fixture/lock-engines-fixture.php") e VEREDA_CAKE_LOCK_HOSTS os endereços
// vistos de dentro do contêiner, "redis=host:porta,memcached=host:porta".
func TestLockEntreGoECake(t *testing.T) {
	command := strings.Fields(os.Getenv("VEREDA_CAKE_LOCK_DOCKER"))
	if len(command) == 0 {
		t.Skip("VEREDA_CAKE_LOCK_DOCKER não definido")
	}
	hosts := map[string][2]string{}
	for _, entry := range strings.Split(os.Getenv("VEREDA_CAKE_LOCK_HOSTS"), ",") {
		name, address, _ := strings.Cut(entry, "=")
		host, port, _ := strings.Cut(address, ":")
		hosts[name] = [2]string{host, port}
	}
	ctx := t.Context()
	for name, p := range enginePairs(t) {
		if name != "redis" && name != "memcached" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			ok, acq := checker(t)
			goLocker := p[0]
			resource := fmt.Sprintf("interop-%d", time.Now().UnixNano())
			hp := hosts[name]

			// O CakePHP segura por 4 s; o Go vê o lock, não entra, não libera
			// com outro token e adquire assim que o Cake solta.
			cake := exec.CommandContext(ctx, command[0], append(command[1:], "hold", name, resource, "4", hp[0], hp[1])...)
			stdout := pipe(t, cake)
			cake.Stderr = os.Stderr
			if err := cake.Start(); err != nil {
				t.Fatal(err)
			}
			lines := bufio.NewScanner(stdout)
			if !lines.Scan() || !strings.HasPrefix(lines.Text(), "acquired ") {
				t.Fatalf("CakePHP não adquiriu: %q", lines.Text())
			}
			cakeToken := strings.TrimPrefix(lines.Text(), "acquired ")
			if !ok(goLocker.IsLocked(ctx, resource)) {
				t.Fatal("o Go não vê o lock do CakePHP")
			}
			if acq(goLocker.Acquire(ctx, resource, 30*time.Second)) != nil {
				t.Fatal("o Go entrou no lock do CakePHP")
			}
			if ok(goLocker.Claim(resource, strings.Repeat("0", 32)).Release(ctx)) {
				t.Fatal("o Go liberou o lock do CakePHP com token alheio")
			}
			if !ok(goLocker.Claim(resource, cakeToken).Refresh(ctx, 60*time.Second)) {
				t.Fatal("o token do CakePHP não renova pelo Go")
			}
			held := acq(goLocker.AcquireWait(ctx, resource, 30*time.Second, 20*time.Second))
			if held == nil {
				t.Fatal("o Go não adquiriu depois da liberação do CakePHP")
			}
			if !lines.Scan() || lines.Text() != "released 1" {
				t.Fatalf("liberação do CakePHP: %q", lines.Text())
			}
			_ = cake.Wait()

			// Agora o Go segura e o CakePHP confere.
			check := func() map[string]bool {
				out, err := exec.CommandContext(ctx, command[0], append(command[1:], "check", name, resource, hp[0], hp[1])...).Output()
				if err != nil {
					t.Fatal(err)
				}
				var state map[string]bool
				if err := json.Unmarshal(out, &state); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				return state
			}
			if state := check(); !state["locked"] || state["acquired"] {
				t.Fatalf("CakePHP com o lock do Go: %v", state)
			}
			ok(held.Release(ctx))
			if state := check(); state["locked"] || !state["acquired"] {
				t.Fatalf("CakePHP depois da liberação do Go: %v", state)
			}
		})
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func pipe(t *testing.T, cmd *exec.Cmd) io.Reader {
	t.Helper()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	return out
}
