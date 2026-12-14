package logging

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"time"
)

// RequestChannel é o canal das linhas de requisição.
const RequestChannel = "request"

// Requests reutiliza o identificador confiável do contexto ou cria um novo, publicado em
// X-Request-ID e guardado no contexto, e registra método, caminho, query,
// status e duração no canal request quando a resposta termina. Os registros
// feitos com o contexto da requisição, inclusive SQL e erros, recebem o mesmo
// request_id. O identificador enviado pelo cliente é ignorado, como no
// RequestDiagnosticsMiddleware da referência.
func Requests(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := RequestID(r.Context())
			if id == "" { id = rand.Text() }
			w.Header().Set("X-Request-ID", id)
			r = r.WithContext(WithRequestID(r.Context(), id))
			recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			started := time.Now()
			defer func() {
				logger.LogAttrs(r.Context(), slog.LevelInfo, "requisição HTTP",
					slog.String(ChannelKey, RequestChannel), slog.String("method", r.Method),
					slog.String("path", r.URL.EscapedPath()), slog.String("query", r.URL.RawQuery),
					slog.Int("status", recorder.status),
					slog.Float64("ms", float64(time.Since(started).Microseconds())/1000))
			}()
			next.ServeHTTP(recorder, r)
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader && code >= 200 {
		s.status, s.wroteHeader = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(p)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
