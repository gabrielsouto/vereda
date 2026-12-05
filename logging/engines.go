package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
)

// DefaultSize e DefaultRotate são os padrões do FileLog: 10 MB por arquivo e
// dez arquivos girados.
const (
	DefaultSize   int64 = 10 << 20
	DefaultRotate       = 10
)

// RotatingFile acrescenta ao arquivo e o gira por tamanho, como o FileLog do
// Cake: antes de cada escrita, se o arquivo chegou a Size bytes, ele vira
// "<arquivo>.<unix>" (ou é apagado com Rotate 0) e só os Rotate mais novos
// ficam. Vários processos podem escrever no mesmo arquivo: quando outro
// processo gira, a escrita seguinte reabre o caminho.
type RotatingFile struct {
	Path string
	// Size é o limite em bytes; 0 desliga a rotação.
	Size int64
	// Rotate é quantos arquivos girados manter; 0 apaga o arquivo cheio.
	Rotate int
	// Mode é a permissão de criação; o padrão é 0644.
	Mode os.FileMode
	Now  func() time.Time

	mu   sync.Mutex
	file *os.File
}

// NewRotatingFile cria a pasta e usa os padrões do Cake.
func NewRotatingFile(path string) (*RotatingFile, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return &RotatingFile{Path: path, Size: DefaultSize, Rotate: DefaultRotate}, nil
}

func (r *RotatingFile) open() error {
	if r.file != nil {
		// Outro processo girou ou apagou o arquivo: reabre o caminho.
		current, errPath := os.Stat(r.Path)
		mine, errFile := r.file.Stat()
		if errPath == nil && errFile == nil && os.SameFile(current, mine) {
			return nil
		}
		_ = r.file.Close()
		r.file = nil
	}
	mode := r.Mode
	if mode == 0 {
		mode = 0o644
	}
	// No Windows a abertura falha por instantes (violação de
	// compartilhamento) enquanto outro processo renomeia o arquivo; algumas
	// novas tentativas cobrem essa janela.
	var err error
	for attempt := 0; attempt < 20; attempt++ {
		var f *os.File
		if f, err = os.OpenFile(r.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, mode); err == nil {
			r.file = f
			return nil
		}
		time.Sleep(5 * time.Millisecond) // violação de compartilhamento

	}
	return err
}

func (r *RotatingFile) rotate() error {
	if r.Size <= 0 {
		return nil
	}
	info, err := os.Stat(r.Path)
	if err != nil || info.Size() < r.Size {
		return nil
	}
	// Um lock ao lado do arquivo serializa a rotação entre processos; o
	// tamanho é conferido de novo porque outro processo pode ter girado.
	guard := flock.New(filepath.Join(filepath.Dir(r.Path), "."+filepath.Base(r.Path)+".lock"))
	if err := guard.Lock(); err != nil {
		return err
	}
	defer guard.Close()
	info, err = os.Stat(r.Path)
	if err != nil || info.Size() < r.Size {
		return nil
	}
	if r.file != nil {
		_ = r.file.Close() // no Windows, o arquivo aberto não muda de nome
		r.file = nil
	}
	if r.Rotate == 0 {
		err = os.Remove(r.Path)
	} else {
		now := time.Now
		if r.Now != nil {
			now = r.Now
		}
		target := r.Path + "." + strconv.FormatInt(now().Unix(), 10)
		for n := 1; ; n++ {
			if _, statErr := os.Stat(target); errors.Is(statErr, os.ErrNotExist) {
				break
			}
			target = fmt.Sprintf("%s.%d.%d", r.Path, now().Unix(), n)
		}
		err = os.Rename(r.Path, target)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	rotated, _ := filepath.Glob(escapeGlob(r.Path) + ".*")
	slices.Sort(rotated)
	for len(rotated) > r.Rotate {
		if err := os.Remove(rotated[0]); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		rotated = rotated[1:]
	}
	return nil
}

func escapeGlob(path string) string {
	replacer := strings.NewReplacer("*", `\*`, "?", `\?`, "[", `\[`)
	if filepath.Separator == '\\' {
		// No Windows a barra invertida é separador, não escape.
		replacer = strings.NewReplacer("*", "[*]", "?", "[?]", "[", "[[]")
	}
	return replacer.Replace(path)
}

func (r *RotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Uma rotação que falha (no Windows, outro processo abrindo o arquivo
	// naquele instante) não custa a linha: ela é tentada na escrita seguinte.
	rotateErr := r.rotate()
	if err := r.open(); err != nil {
		return 0, errors.Join(err, rotateErr)
	}
	return r.file.Write(p)
}

func (r *RotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}

// ParseSize lê tamanhos como o Text::parseFileSize do Cake: "10MB", "512K",
// "1 GB" ou bytes, em múltiplos de 1024.
func ParseSize(text string) (int64, error) {
	s := strings.ToUpper(strings.TrimSpace(text))
	units := []struct {
		suffix string
		shift  uint
	}{{"TB", 40}, {"GB", 30}, {"MB", 20}, {"KB", 10}, {"T", 40}, {"G", 30}, {"M", 20}, {"K", 10}, {"B", 0}}
	for _, unit := range units {
		if number, ok := strings.CutSuffix(s, unit.suffix); ok {
			n, err := strconv.ParseFloat(strings.TrimSpace(number), 64)
			if err != nil || n < 0 {
				return 0, fmt.Errorf("logging: tamanho inválido %q", text)
			}
			return int64(n * float64(int64(1)<<unit.shift)), nil
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("logging: tamanho inválido %q", text)
	}
	return n, nil
}

// ColorMode escolhe a saída do console, como outputAs do ConsoleLog.
type ColorMode int

const (
	// ColorAuto pinta quando a saída é um terminal e NO_COLOR não está
	// definido, como o ConsoleOutput.
	ColorAuto ColorMode = iota
	ColorAlways
	ColorNever
)

// ParseColorMode lê "auto", "color"/"always" e "plain"/"never"/"raw".
func ParseColorMode(text string) (ColorMode, error) {
	switch strings.ToLower(text) {
	case "", "auto":
		return ColorAuto, nil
	case "color", "always":
		return ColorAlways, nil
	case "plain", "never", "raw":
		return ColorNever, nil
	}
	return 0, fmt.Errorf("logging: modo de cor desconhecido %q", text)
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Console escreve no formato do ConsoleLog: sem quebra de nível em arquivos
// e, com cor, cada linha na cor do nível. Use os.Stderr como o Cake.
func Console(w io.Writer, level slog.Leveler, mode ColorMode) *LineHandler {
	color := mode == ColorAlways
	if mode == ColorAuto {
		color = isTerminal(w) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	}
	return NewLineHandler(w, &LineOptions{Level: level, Color: color})
}

// Memory guarda as linhas formatadas, sem data, como o ArrayLog. Lines lê e
// Clear esvazia; os handlers derivados dividem a mesma memória.
type Memory struct {
	*LineHandler
	store *memoryLines
}

type memoryLines struct {
	mu    sync.Mutex
	lines []string
}

func (m *memoryLines) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lines = append(m.lines, strings.TrimSuffix(string(p), "\n"))
	return len(p), nil
}

// NewMemory cria o coletor.
func NewMemory(level slog.Leveler) *Memory {
	store := &memoryLines{}
	return &Memory{LineHandler: NewLineHandler(store, &LineOptions{Level: level, OmitDate: true}), store: store}
}

// Lines devolve uma cópia das linhas, como ArrayLog::read().
func (m *Memory) Lines() []string {
	m.store.mu.Lock()
	defer m.store.mu.Unlock()
	return slices.Clone(m.store.lines)
}

// Clear esvazia a memória, como ArrayLog::clear().
func (m *Memory) Clear() {
	m.store.mu.Lock()
	defer m.store.mu.Unlock()
	m.store.lines = nil
}

// Facilidades do syslog mais usadas.
const (
	FacilityUser   = 1
	FacilityLocal0 = 16
)

// SyslogOptions configura o destino syslog, como o SyslogLog.
type SyslogOptions struct {
	// Network e Address apontam o servidor ("udp", "127.0.0.1:514"). Vazios,
	// usa o socket local (/dev/log, /var/run/syslog ou /var/run/log).
	Network, Address string
	// Tag é o prefixo de cada linha, o 'prefix' do Cake; o padrão é o nome
	// do executável.
	Tag string
	// Facility é a facilidade; o padrão é FacilityUser, como LOG_USER.
	Facility int
	Level    slog.Leveler
}

// syslogSeverity mapeia os níveis como o $_levelMap do SyslogLog.
func syslogSeverity(level slog.Level) int {
	return map[string]int{"emergency": 0, "alert": 1, "critical": 2, "error": 3,
		"warning": 4, "notice": 5, "info": 6, "debug": 7}[LevelName(level)]
}

type syslogWriter struct {
	opts  SyslogOptions
	mu    sync.Mutex
	conn  net.Conn
	local bool
	host  string
}

func (s *syslogWriter) dial() error {
	if s.opts.Network != "" || s.opts.Address != "" {
		network := s.opts.Network
		if network == "" {
			network = "udp"
		}
		conn, err := net.Dial(network, s.opts.Address)
		if err != nil {
			return err
		}
		s.conn, s.local = conn, false
		return nil
	}
	for _, network := range []string{"unixgram", "unix"} {
		for _, path := range []string{"/dev/log", "/var/run/syslog", "/var/run/log"} {
			if conn, err := net.Dial(network, path); err == nil {
				s.conn, s.local = conn, true
				return nil
			}
		}
	}
	return errors.New("logging: syslog local indisponível; informe Network e Address")
}

// send escreve uma mensagem no formato que o log/syslog usa: RFC 3164 com
// carimbo curto no socket local e RFC 3339 com o host na rede.
func (s *syslogWriter) send(priority int, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid := os.Getpid()
	now := time.Now()
	format := func() string {
		if s.local {
			return fmt.Sprintf("<%d>%s %s[%d]: %s\n", priority, now.Format(time.Stamp), s.opts.Tag, pid, message)
		}
		return fmt.Sprintf("<%d>%s %s %s[%d]: %s\n", priority, now.Format(time.RFC3339), s.host, s.opts.Tag, pid, message)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if s.conn == nil {
			if err := s.dial(); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(s.conn, format()); err == nil {
			return nil
		} else if attempt == 1 {
			return err
		}
		_ = s.conn.Close()
		s.conn = nil
	}
	return nil
}

// Syslog é o handler: cada linha da mensagem vira uma entrada "nível:
// mensagem", com a prioridade do nível, como o SyslogLog.
type Syslog struct {
	*LineHandler
	w *syslogWriter
}

// NewSyslog conecta ao syslog e devolve o handler; feche ao encerrar.
func NewSyslog(opts SyslogOptions) (*Syslog, error) {
	if opts.Tag == "" {
		opts.Tag = filepath.Base(os.Args[0])
	}
	if opts.Facility == 0 {
		opts.Facility = FacilityUser
	}
	host, _ := os.Hostname()
	w := &syslogWriter{opts: opts, host: host}
	if err := w.dial(); err != nil {
		return nil, err
	}
	return &Syslog{LineHandler: NewLineHandler(io.Discard, &LineOptions{Level: opts.Level, OmitDate: true}), w: w}, nil
}

func (s *Syslog) Handle(_ context.Context, record slog.Record) error {
	priority := s.w.opts.Facility*8 + syslogSeverity(record.Level)
	var errs error
	for _, line := range strings.Split(record.Message, "\n") {
		r := record.Clone()
		r.Message = line
		errs = errors.Join(errs, s.w.send(priority, s.Format(r)))
	}
	return errs
}

func (s *Syslog) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &Syslog{LineHandler: s.LineHandler.WithAttrs(attrs).(*LineHandler), w: s.w}
}

func (s *Syslog) WithGroup(name string) slog.Handler {
	return &Syslog{LineHandler: s.LineHandler.WithGroup(name).(*LineHandler), w: s.w}
}

// Close encerra a conexão.
func (s *Syslog) Close() error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if s.w.conn == nil {
		return nil
	}
	err := s.w.conn.Close()
	s.w.conn = nil
	return err
}
