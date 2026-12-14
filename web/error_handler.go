package web

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"mime"
	"strings"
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

// ErrorDetails is safe to expose to an application-defined renderer.
// The private cause and stack are logged separately.
type ErrorDetails struct {
	Status    int
	Message   string
	RequestID string
}

type errorPage = ErrorDetails

// ErrorRenderer prepares a replacement response without committing headers.
// The status cannot be changed; a failed renderer falls back to the default.
type ErrorRenderer func(*http.Request, Format, ErrorDetails) ([]byte, string, error)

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
	Renderer ErrorRenderer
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
		state := &errorResponseWriter{ResponseWriter: w, request: r, id: id, logger: h.Logger, renderer:h.Renderer}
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
	renderer  ErrorRenderer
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

func errorState(w http.ResponseWriter) *errorResponseWriter {
	for w!=nil {
		if state,ok:=w.(*errorResponseWriter);ok{return state}
		wrapper,ok:=w.(interface{Unwrap() http.ResponseWriter})
		if !ok{return nil}
		w=wrapper.Unwrap()
	}
	return nil
}

func customError(w http.ResponseWriter, format Format, page errorPage) bool {
	state:=errorState(w)
	if state==nil||state.renderer==nil||state.committed{return false}
	page.RequestID=state.id
	body,contentType,err:=callRenderer(state.renderer,state.request,format,page)
	if err==nil {
		media,_,parseErr:=mime.ParseMediaType(contentType)
		if parseErr!=nil||!strings.Contains(media,"/")||strings.ContainsAny(contentType,"\r\n"){
			err=errors.New("web: tipo de conteúdo do renderer de erro inválido")
		}
	}
	if err!=nil {
		state.report(http.StatusInternalServerError,err,"")
		return false
	}
	errorHeaders(w)
	w.Header().Set("Content-Type",contentType)
	w.WriteHeader(page.Status)
	if state.request.Method!=http.MethodHead{_,_=w.Write(body)}
	return true
}

func callRenderer(renderer ErrorRenderer,r *http.Request,format Format,page ErrorDetails)(body []byte,contentType string,err error){
	defer func(){if v:=recover();v!=nil{body=nil;contentType="";err=fmt.Errorf("panic no renderer de erro: %v",v)}}()
	return renderer(r,format,page)
}
