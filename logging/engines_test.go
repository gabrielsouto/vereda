package logging

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var psrLevels = []string{"debug", "info", "notice", "warning", "error", "critical", "alert", "emergency"}

func logAll(t *testing.T, logger *slog.Logger, prefix string) {
	t.Helper()
	for _, name := range psrLevels {
		level, err := ParseLevel(name)
		if err != nil {
			t.Fatal(err)
		}
		logger.Log(context.Background(), level, prefix+name)
	}
}

func readLines(t *testing.T, path string, cut int) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		lines = append(lines, line[min(cut, len(line)):])
	}
	return lines
}

var datePattern = regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d:\d\d `)

// logScenario é o mesmo roteiro de log-engines-fixture.php.
func logScenario(t *testing.T) map[string]any {
	dir := t.TempDir()
	report := map[string]any{}

	memory := NewMemory(nil)
	logAll(t, slog.New(memory), "mensagem ")
	slog.New(memory).Info("usuário {user} entrou", "user", "ana")
	report["memory"] = memory.Lines()
	memory.Clear()
	report["memory_cleared"] = []string{}
	if lines := memory.Lines(); len(lines) != 0 {
		report["memory_cleared"] = lines
	}

	dated := &RotatingFile{Path: filepath.Join(dir, "datado.log")}
	slog.New(NewLineHandler(dated, nil)).Warn("com data")
	_ = dated.Close()
	report["dated"] = readLines(t, dated.Path, 0)[0]

	rotating := &RotatingFile{Path: filepath.Join(dir, "girando.log"), Size: 100, Rotate: 2}
	logger := slog.New(NewLineHandler(rotating, nil))
	for i := 1; i <= 12; i++ {
		logger.Info(fmt.Sprintf("linha %02d com algum texto", i))
		if i%2 == 0 {
			time.Sleep(1050 * time.Millisecond)
		}
	}
	_ = rotating.Close()
	rotated, _ := filepath.Glob(rotating.Path + ".*")
	slices.Sort(rotated)
	report["rotation"] = map[string]any{
		"rotated": len(rotated),
		"current": readLines(t, rotating.Path, 20),
		"oldest":  readLines(t, rotated[0], 20),
	}

	dropping := &RotatingFile{Path: filepath.Join(dir, "descarte.log"), Size: 50, Rotate: 0}
	logger = slog.New(NewLineHandler(dropping, nil))
	for i := 1; i <= 5; i++ {
		logger.Info(fmt.Sprintf("linha %02d com algum texto", i))
	}
	_ = dropping.Close()
	dropped, _ := filepath.Glob(dropping.Path + ".*")
	report["drop"] = map[string]any{"rotated": len(dropped), "current": readLines(t, dropping.Path, 20)}

	for name, mode := range map[string]ColorMode{"color": ColorAlways, "plain": ColorNever} {
		path := filepath.Join(dir, "console-"+name+".txt")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		logAll(t, slog.New(Console(f, nil, mode)), "console ")
		_ = f.Close()
		var lines []string
		for _, line := range readLines(t, path, 0) {
			lines = append(lines, datePattern.ReplaceAllString(line, ""))
		}
		report["console_"+name] = lines
	}
	return report
}

func TestEnginesDeLogComoCake(t *testing.T) {
	got := logScenario(t)
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var normalized map[string]any
	if err := json.Unmarshal(raw, &normalized); err != nil {
		t.Fatal(err)
	}
	if !datePattern.MatchString(normalized["dated"].(string) + " ") {
		t.Fatalf("data: %q", normalized["dated"])
	}
	path := os.Getenv("VEREDA_CAKE_LOG_ENGINES_FIXTURE")
	if path == "" {
		if m := normalized["memory"].([]any); m[8] != "info: usuário ana entrou" || m[4] != "error: mensagem error" {
			t.Fatalf("memória: %v", m)
		}
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string]any
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	for key, want := range expected {
		if key == "dated" {
			want = datePattern.ReplaceAllString(want.(string), "")
			normalized[key] = datePattern.ReplaceAllString(normalized[key].(string), "")
		}
		if !reflect.DeepEqual(normalized[key], want) {
			t.Errorf("%s:\n Go      %v\n CakePHP %v", key, normalized[key], want)
		}
	}
}

// Vários escritores giram o mesmo arquivo sem perder nem misturar linhas.
func TestRotacaoConcorrente(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	const writers, lines = 4, 200
	var wg sync.WaitGroup
	for w := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Um RotatingFile por escritor faz o papel de processos distintos.
			file := &RotatingFile{Path: path, Size: 4096, Rotate: 1000}
			defer file.Close()
			logger := slog.New(NewLineHandler(file, nil))
			for i := range lines {
				logger.Info(fmt.Sprintf("escritor %d linha %03d", w, i))
			}
		}()
	}
	wg.Wait()
	files, _ := filepath.Glob(path + "*")
	seen := map[string]bool{}
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := datePattern.ReplaceAllString(scanner.Text(), "")
			if !strings.HasPrefix(line, "info: escritor ") || seen[line] {
				t.Fatalf("linha inválida ou repetida em %s: %q", file, scanner.Text())
			}
			seen[line] = true
		}
		f.Close()
	}
	if len(seen) != writers*lines {
		t.Fatalf("%d linhas, esperado %d (arquivos %d)", len(seen), writers*lines, len(files))
	}
}

func TestParseSize(t *testing.T) {
	for text, want := range map[string]int64{"10MB": 10 << 20, "512K": 512 << 10, "1 GB": 1 << 30, "2048": 2048, "1.5kb": 1536} {
		if got, err := ParseSize(text); err != nil || got != want {
			t.Errorf("%s: %d, %v", text, got, err)
		}
	}
	if _, err := ParseSize("muito"); err == nil {
		t.Error("tamanho inválido aceito")
	}
}

// O syslog recebe uma entrada por linha da mensagem, com a prioridade do
// nível como no $_levelMap do SyslogLog e a facilidade informada.
func TestSyslog(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	handler, err := NewSyslog(SyslogOptions{Network: "udp", Address: conn.LocalAddr().String(), Tag: "minhaapp", Facility: FacilityLocal0})
	if err != nil {
		t.Fatal(err)
	}
	defer handler.Close()
	logger := slog.New(handler)
	logger.Error("falhou\nsegunda linha", "pedido", 7)
	logger.Log(context.Background(), LevelNotice, "aviso")
	want := []string{"<131>", "minhaapp[", "]: error: falhou pedido=7", "<131>", "]: error: segunda linha pedido=7", "<133>", "]: notice: aviso"}
	var got []string
	buf := make([]byte, 2048)
	for range 3 {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, string(buf[:n]))
	}
	all := strings.Join(got, "")
	for _, part := range want {
		if !strings.Contains(all, part) {
			t.Fatalf("syslog sem %q:\n%s", part, all)
		}
	}
}

type failing struct{ slog.Handler }

func (failing) Handle(context.Context, slog.Record) error { return errors.New("disco cheio") }

// Um destino com falha não impede os demais e o erro volta ao chamador.
func TestFalhaDeDestino(t *testing.T) {
	memory := NewMemory(nil)
	router := &Router{destinations: []Destination{
		{Name: "quebrado", Handler: failing{NewMemory(nil)}},
		{Name: "memoria", Handler: memory},
	}}
	err := router.Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelError, "registro", 0))
	if err == nil || !strings.Contains(err.Error(), "disco cheio") {
		t.Fatalf("erro do destino: %v", err)
	}
	if lines := memory.Lines(); len(lines) != 1 || lines[0] != "error: registro" {
		t.Fatalf("o outro destino não recebeu: %v", lines)
	}
}
