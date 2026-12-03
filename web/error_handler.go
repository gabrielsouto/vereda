package web

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gabrielsouto/vereda/logging"
	"github.com/gabrielsouto/vereda/view"
)

// HTTPError associa um erro de domínio a um status e uma mensagem pública.
// As causas e as mensagens de erros 5xx ficam no log.
type HTTPError struct {
	Status  int
	Message string
	Cause   error
}

func (e HTTPError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e HTTPError) Unwrap() error { return e.Cause }

type errorPage struct {
	Status    int
	Message   string
	RequestID string
}

func describeError(err error) errorPage {
	var domain HTTPError
	var domainPtr *HTTPError
	if errors.As(err, &domainPtr) && domainPtr != nil {
		domain = *domainPtr
	} else {
		errors.As(err, &domain)
	}
	switch {
	case domain.Status >= 400 && domain.Status < 500:
		message := domain.Message
		if message == "" {
			message = http.StatusText(domain.Status)
		}
		return errorPage{Status: domain.Status, Message: message}
	case domain.Status >= 500 && domain.Status < 600:
		return errorPage{Status: domain.Status, Message: "Erro interno"}
	case errors.Is(err, ErrNotFound):
		return errorPage{Status: http.StatusNotFound, Message: "Recurso não encontrado"}
	case errors.Is(err, ErrBadRequest):
		return errorPage{Status: http.StatusBadRequest, Message: "JSON inválido"}
	case errors.Is(err, ErrConflict):
		return errorPage{Status: http.StatusConflict, Message: "Conflito com os registros existentes"}
	case errors.Is(err, ErrUnauthorized):
		return errorPage{Status: http.StatusUnauthorized, Message: "Autenticação necessária"}
	case errors.Is(err, ErrForbidden):
		return errorPage{Status: http.StatusForbidden, Message: "Acesso negado"}
	default:
		return errorPage{Status: http.StatusInternalServerError, Message: "Erro interno"}
	}
}

// ErrorHandler correlaciona erros e recupera panics antes do envio da resposta.
// Views fornece as páginas de erro HTML. Logger assume slog.Default se omitido.
type ErrorHandler struct {
	Views  *view.View
	Logger *slog.Logger
}

func (h ErrorHandler) Middleware(next http.Handler) http.Handler {
	if h.Logger == nil {
		h.Logger = slog.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Com logging.Requests à frente, o erro usa o mesmo identificador da
		// linha da requisição e das consultas.
		id := logging.RequestID(r.Context())
		if id == "" {
			id = rand.Text()
			r = r.WithContext(logging.WithRequestID(r.Context(), id))
		}
		state := &errorResponseWriter{ResponseWriter: w, request: r, id: id, logger: h.Logger}
		state.Header().Set("X-Request-ID", state.id)
		defer func() {
			if recovered := recover(); recovered != nil {
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}
				state.report(http.StatusInternalServerError, fmt.Errorf("panic: %v", recovered), string(debug.Stack()))
				if state.committed {
					panic(http.ErrAbortHandler)
				}
				page := errorPage{Status: http.StatusInternalServerError, Message: "Erro interno"}
				if wantsJSON(r) {
					writeJSONFailure(state, page)
				} else {
					writeHTMLFailure(state, r, h.Views, page, nil)
				}
			}
		}()
		next.ServeHTTP(state, r)
	})
}

type errorResponseWriter struct {
	http.ResponseWriter
	request   *http.Request
	id        string
	logger    *slog.Logger
	committed bool
}

func (w *errorResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *errorResponseWriter) WriteHeader(code int) {
	if code >= 200 || code == http.StatusSwitchingProtocols {
		w.committed = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *errorResponseWriter) Write(p []byte) (int, error) {
	w.committed = true
	return w.ResponseWriter.Write(p)
}

func (w *errorResponseWriter) FlushError() error {
	w.committed = true
	return http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *errorResponseWriter) report(status int, err error, stack string) {
	level := slog.LevelWarn
	if status >= 500 {
		level = slog.LevelError
	}
	args := []any{
		"request_id", w.id, "method", w.request.Method, "path", w.request.URL.EscapedPath(),
		"status", status, "error", err,
	}
	if stack != "" {
		args = append(args, "stack", stack)
	}
	w.logger.Log(w.request.Context(), level, "falha HTTP", args...)
}

func reportHTTPError(w http.ResponseWriter, status int, err error) {
	for w != nil {
		if state, ok := w.(*errorResponseWriter); ok {
			state.report(status, err, "")
			return
		}
		wrapper, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		w = wrapper.Unwrap()
	}
	if status >= 500 {
		log.Print(err)
	}
}
