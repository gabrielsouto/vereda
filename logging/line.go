package logging

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// LevelName devolve o nome PSR-3 do nível em minúsculas, como os logs do
// CakePHP o escrevem ("error", "warning", "notice"...).
func LevelName(level slog.Level) string {
	switch {
	case level >= LevelEmergency:
		return "emergency"
	case level >= LevelAlert:
		return "alert"
	case level >= LevelCritical:
		return "critical"
	case level >= slog.LevelError:
		return "error"
	case level >= slog.LevelWarn:
		return "warning"
	case level >= LevelNotice:
		return "notice"
	case level >= slog.LevelInfo:
		return "info"
	}
	return "debug"
}

// DateLayout é o formato de data do DefaultFormatter do Cake (Y-m-d H:i:s).
const DateLayout = "2006-01-02 15:04:05"

// LineOptions configura o formato de linha do DefaultFormatter:
// "2026-12-05 06:00:00 error: mensagem".
type LineOptions struct {
	// Level é o nível mínimo; o padrão aceita tudo, de debug para cima.
	Level slog.Leveler
	// OmitDate tira a data, como includeDate => false (syslog e memória).
	OmitDate bool
	// DateLayout troca o formato da data; o padrão é DateLayout.
	DateLayout string
	// Color pinta a linha com a cor do nível, como o ConsoleLog com saída
	// colorida: vermelho de error para cima, amarelo em warning e debug,
	// ciano em notice e info.
	Color bool
}

// LineHandler escreve um registro por linha no formato do DefaultFormatter.
// Atributos citados na mensagem como {chave} são interpolados, como faz o
// BaseLog::interpolate(); os demais seguem a mensagem como chave=valor.
type LineHandler struct {
	opts   LineOptions
	out    *lineOutput
	attrs  []slog.Attr
	groups []string
}

type lineOutput struct {
	mu sync.Mutex
	w  io.Writer
}

// NewLineHandler cria o handler que escreve em w.
func NewLineHandler(w io.Writer, opts *LineOptions) *LineHandler {
	h := &LineHandler{out: &lineOutput{w: w}}
	if opts != nil {
		h.opts = *opts
	}
	return h
}

func (h *LineHandler) Enabled(_ context.Context, level slog.Level) bool {
	min := slog.LevelDebug
	if h.opts.Level != nil {
		min = h.opts.Level.Level()
	}
	return level >= min
}

func (h *LineHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *h
	next.attrs = append(append([]slog.Attr(nil), h.attrs...), qualify(h.groups, attrs)...)
	return &next
}

func (h *LineHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	next := *h
	next.groups = append(append([]string(nil), h.groups...), name)
	return &next
}

func qualify(groups []string, attrs []slog.Attr) []slog.Attr {
	if len(groups) == 0 {
		return attrs
	}
	prefix := strings.Join(groups, ".") + "."
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = slog.Attr{Key: prefix + a.Key, Value: a.Value}
	}
	return out
}

// Format monta a linha sem a quebra final.
func (h *LineHandler) Format(record slog.Record) string {
	attrs := append([]slog.Attr(nil), h.attrs...)
	var own []slog.Attr
	record.Attrs(func(a slog.Attr) bool {
		own = append(own, a)
		return true
	})
	attrs = append(attrs, qualify(h.groups, own)...)
	message, rest := interpolate(record.Message, attrs)
	var b strings.Builder
	if !h.opts.OmitDate {
		layout := h.opts.DateLayout
		if layout == "" {
			layout = DateLayout
		}
		t := record.Time
		if t.IsZero() {
			t = time.Now()
		}
		b.WriteString(t.Format(layout))
		b.WriteByte(' ')
	}
	b.WriteString(LevelName(record.Level))
	b.WriteString(": ")
	b.WriteString(message)
	if len(rest) > 0 {
		var text bytes.Buffer
		th := slog.NewTextHandler(&text, &slog.HandlerOptions{ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && (a.Key == slog.TimeKey || a.Key == slog.LevelKey || a.Key == slog.MessageKey) {
				return slog.Attr{}
			}
			return a
		}})
		r := slog.NewRecord(time.Time{}, record.Level, "", 0)
		r.AddAttrs(rest...)
		_ = th.Handle(context.Background(), r)
		b.WriteByte(' ')
		b.WriteString(strings.TrimSpace(text.String()))
	}
	line := b.String()
	if h.opts.Color {
		line = colorize(record.Level, line)
	}
	return line
}

func (h *LineHandler) Handle(_ context.Context, record slog.Record) error {
	line := h.Format(record) + "\n"
	h.out.mu.Lock()
	defer h.out.mu.Unlock()
	_, err := io.WriteString(h.out.w, line)
	return err
}

// interpolate troca {chave} pelo valor do atributo, como o BaseLog do Cake,
// e devolve os atributos que a mensagem não citou.
func interpolate(message string, attrs []slog.Attr) (string, []slog.Attr) {
	if !strings.Contains(message, "{") {
		return message, attrs
	}
	var rest []slog.Attr
	for _, a := range attrs {
		placeholder := "{" + a.Key + "}"
		if strings.Contains(message, placeholder) {
			message = strings.ReplaceAll(message, placeholder, fmt.Sprint(a.Value.Resolve().Any()))
			continue
		}
		rest = append(rest, a)
	}
	return message, rest
}

// colorize aplica os estilos do ConsoleOutput do Cake.
func colorize(level slog.Level, line string) string {
	code := "33" // amarelo: warning e debug
	switch name := LevelName(level); name {
	case "emergency", "alert", "critical", "error":
		code = "31"
	case "notice", "info":
		code = "36"
	}
	return "\033[" + code + "m" + line + "\033[0m"
}
