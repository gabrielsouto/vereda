// Package logging distribui os registros do log/slog entre destinos por
// nível e por canal, como as configurações de Log::setConfig() do CakePHP
// com 'levels' e 'scopes'. O Router acrescenta o identificador da
// requisição guardado no contexto e mascara credenciais antes de entregar o
// registro a cada destino.
package logging

import (
	"github.com/gabrielsouto/vereda/telemetry"
	"context"
	"log/slog"
	"regexp"
	"slices"
)

// ChannelKey é o atributo que escolhe o canal, o "scope" do CakePHP.
const ChannelKey = "channel"

// RequestIDKey é o atributo acrescentado a partir do contexto.
const RequestIDKey = "request_id"

// Destination recebe os registros de certos níveis e canais.
type Destination struct {
	Name    string
	Handler slog.Handler
	// Levels lista os níveis aceitos; vazio aceita todos.
	Levels []slog.Level
	// Channels lista os canais aceitos. Sem canais e sem AnyChannel, o
	// destino só recebe registros sem canal, como 'scopes' => false no Cake.
	Channels   []string
	AnyChannel bool
}

func (d Destination) accepts(level slog.Level, channel string) bool {
	if len(d.Levels) > 0 && !slices.Contains(d.Levels, level) {
		return false
	}
	switch {
	case d.AnyChannel:
		return true
	case channel == "":
		return len(d.Channels) == 0
	}
	return slices.Contains(d.Channels, channel)
}

// Router é um slog.Handler que entrega cada registro aos destinos que o
// aceitam.
type Router struct {
	destinations []Destination
	channel      string
}

// New monta o logger a partir dos destinos.
func New(destinations ...Destination) *slog.Logger {
	return slog.New(&Router{destinations: destinations})
}

// Channel devolve um logger cujos registros saem no canal informado.
func Channel(logger *slog.Logger, name string) *slog.Logger {
	return logger.With(ChannelKey, name)
}

func (r *Router) Enabled(ctx context.Context, level slog.Level) bool {
	for _, d := range r.destinations {
		if (len(d.Levels) == 0 || slices.Contains(d.Levels, level)) && d.Handler.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (r *Router) Handle(ctx context.Context, record slog.Record) (err error) {
	kind := telemetry.LogDebug
	switch {
	case record.Level >= slog.LevelError: kind = telemetry.LogError
	case record.Level >= slog.LevelWarn: kind = telemetry.LogWarn
	case record.Level >= slog.LevelInfo: kind = telemetry.LogInfo
	}
	finish := telemetry.Begin(ctx, kind)
	defer func() { finish(telemetry.Result(err)) }()
	channel := r.channel
	clean := slog.NewRecord(record.Time, record.Level, Mask(record.Message), record.PC)
	hasID := false
	record.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case ChannelKey:
			channel = a.Value.String()
			return true // o canal decide o destino e já vai no prefixo do Router
		case RequestIDKey:
			hasID = true
		}
		clean.AddAttrs(redact(a))
		return true
	})
	if id := RequestID(ctx); id != "" && !hasID {
		clean.AddAttrs(slog.String(RequestIDKey, id))
	}
	if channel != "" {
		clean.AddAttrs(slog.String(ChannelKey, channel))
	}
	var first error
	for _, d := range r.destinations {
		if !d.accepts(record.Level, channel) || !d.Handler.Enabled(ctx, record.Level) {
			continue
		}
		if err := d.Handler.Handle(ctx, clean.Clone()); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (r *Router) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := &Router{channel: r.channel, destinations: slices.Clone(r.destinations)}
	var kept []slog.Attr
	for _, a := range attrs {
		if a.Key == ChannelKey {
			next.channel = a.Value.String()
			continue
		}
		kept = append(kept, redact(a))
	}
	if len(kept) > 0 {
		for i := range next.destinations {
			next.destinations[i].Handler = next.destinations[i].Handler.WithAttrs(kept)
		}
	}
	return next
}

func (r *Router) WithGroup(name string) slog.Handler {
	next := &Router{channel: r.channel, destinations: slices.Clone(r.destinations)}
	for i := range next.destinations {
		next.destinations[i].Handler = next.destinations[i].Handler.WithGroup(name)
	}
	return next
}

type requestIDKey struct{}
type loggerKey struct{}

// WithLogger disponibiliza o logger da aplicação no contexto.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

// FromContext devolve o logger da aplicação ou o padrão do processo.
func FromContext(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok && logger != nil {
		return logger
	}
	return slog.Default()
}

// WithRequestID guarda o identificador da requisição no contexto.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID devolve o identificador guardado por WithRequestID.
func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// Masked é o texto que substitui credenciais.
const Masked = "xxxxx"

var (
	sensitiveKey   = regexp.MustCompile(`(?i)(pass(word|wd)?|secret|token|authorization|cookie|api[_-]?key|dsn|salt)`)
	sensitivePair  = regexp.MustCompile(`(?i)\b((?:pass(?:word|wd)?|secret|token|api[_-]?key|salt)[A-Za-z_]*)=([^&\s"']+)`)
	urlCredentials = regexp.MustCompile(`(://[^:/@\s]+:)[^@\s]+@`)
)

// Mask esconde senhas em URLs (usuario:senha@host) e valores de pares
// sensíveis como token=... ou password=... em textos livres.
func Mask(text string) string {
	text = urlCredentials.ReplaceAllString(text, "${1}"+Masked+"@")
	return sensitivePair.ReplaceAllString(text, "${1}="+Masked)
}

// Secret embrulha um valor que nunca deve ir ao log.
type Secret string

func (Secret) LogValue() slog.Value { return slog.StringValue(Masked) }

func redact(a slog.Attr) slog.Attr {
	if a.Value.Kind() == slog.KindGroup {
		group := a.Value.Group()
		masked := make([]slog.Attr, len(group))
		for i, inner := range group {
			masked[i] = redact(inner)
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(masked...)}
	}
	if sensitiveKey.MatchString(a.Key) {
		return slog.String(a.Key, Masked)
	}
	if a.Value.Kind() == slog.KindString || a.Value.Kind() == slog.KindAny || a.Value.Kind() == slog.KindLogValuer {
		value := a.Value.Resolve()
		if value.Kind() == slog.KindString {
			return slog.String(a.Key, Mask(value.String()))
		}
		if value.Kind() == slog.KindAny {
			if err, ok := value.Any().(error); ok {
				return slog.String(a.Key, Mask(err.Error()))
			}
		}
		return slog.Attr{Key: a.Key, Value: value}
	}
	return a
}
