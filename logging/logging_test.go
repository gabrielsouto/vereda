package logging_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gabrielsouto/vereda/logging"
	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/web"
)

type sink struct{ bytes.Buffer }

func (s *sink) handler() slog.Handler {
	return slog.NewTextHandler(&s.Buffer, &slog.HandlerOptions{Level: slog.LevelDebug})
}

func (s *sink) lines() []string {
	text := strings.TrimSpace(s.String())
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// fakeDB aceita qualquer comando; serve para observar o log de SQL sem driver.
type fakeDB struct{}

func (fakeDB) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errors.New("sem banco")
}
func (fakeDB) ExecContext(context.Context, string, ...any) (sql.Result, error) { return nil, nil }

type sinks struct{ debug, errs, queries, requests, audit sink }

func newLogger(s *sinks) *slog.Logger {
	return logging.New(
		logging.Destination{Name: "debug", Handler: s.debug.handler(), Levels: []slog.Level{slog.LevelDebug, slog.LevelInfo}},
		logging.Destination{Name: "error", Handler: s.errs.handler(), Levels: []slog.Level{slog.LevelWarn, slog.LevelError}},
		logging.Destination{Name: "queries", Handler: s.queries.handler(), Channels: []string{orm.QueriesChannel}},
		logging.Destination{Name: "request", Handler: s.requests.handler(), Channels: []string{logging.RequestChannel}},
		logging.Destination{Name: "audit", Handler: s.audit.handler(), Channels: []string{"audit"}},
	)
}

func TestMesmoIdentificadorNaRequisicaoNoErroENaConsulta(t *testing.T) {
	var s sinks
	logger := newLogger(&s)
	db := orm.LogQueries(fakeDB{}, logger)
	action := web.JSON(func(r *http.Request) (map[string]string, error) {
		ctx := r.Context()
		if _, err := db.ExecContext(ctx, "UPDATE articles SET title = @p1 WHERE id = @p2", "Pauta", 10); err != nil {
			return nil, err
		}
		logging.Channel(logger, "audit").InfoContext(ctx, "consulta de diagnóstico", "q", r.URL.Query().Get("q"),
			"token", r.URL.Query().Get("token"), "dsn", "sqlserver://vereda_app:senha-real@127.0.0.1:11433")
		return nil, web.HTTPError{Status: http.StatusServiceUnavailable, Message: "Serviço indisponível",
			Cause: errors.New("índice fora do ar; conexão mysql://root:outra-senha@db/cms password=segredo3")}
	})
	handler := logging.Requests(logger)(web.ErrorHandler{Logger: logger}.Middleware(action))
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/diagnostics/logging?q=pauta&token=segredo1", nil)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Request-ID", "forjado-pelo-cliente")
	handler.ServeHTTP(response, request)

	id := response.Header().Get("X-Request-ID")
	if response.Code != http.StatusServiceUnavailable || id == "" || id == "forjado-pelo-cliente" {
		t.Fatalf("resposta %d com identificador %q", response.Code, id)
	}
	expect := func(name string, s *sink, count int, fragments ...string) {
		t.Helper()
		lines := s.lines()
		if len(lines) != count {
			t.Fatalf("%s: %d linhas, esperava %d:\n%s", name, len(lines), count, s.String())
		}
		for _, fragment := range append(fragments, "request_id="+id) {
			if !strings.Contains(lines[0], fragment) {
				t.Errorf("%s: faltou %q em %s", name, fragment, lines[0])
			}
		}
	}
	expect("requisição", &s.requests, 1, "level=INFO", "status=503", "path=/diagnostics/logging", "query=\"q=pauta&token=xxxxx\"")
	expect("erro", &s.errs, 1, "level=ERROR", "msg=\"falha HTTP\"", "status=503", "root:xxxxx@db", "password=xxxxx")
	expect("consulta", &s.queries, 1, "level=DEBUG", "sql=\"UPDATE articles SET title = @p1 WHERE id = @p2\"", "params=2", "channel=queries")
	expect("auditoria", &s.audit, 1, "level=INFO", "q=pauta", "token=xxxxx", "dsn=xxxxx", "channel=audit")
	if s.debug.Len() != 0 {
		t.Fatalf("registros com canal não devem chegar ao destino sem canal:\n%s", s.debug.String())
	}
	for _, out := range []*sink{&s.debug, &s.errs, &s.queries, &s.requests, &s.audit} {
		for _, secret := range []string{"segredo1", "senha-real", "outra-senha", "segredo3", "Pauta"} {
			if strings.Contains(out.String(), secret) {
				t.Errorf("o valor %q vazou para o log:\n%s", secret, out.String())
			}
		}
	}
}

func TestNiveisCanaisEAtributos(t *testing.T) {
	var s sinks
	logger := newLogger(&s)
	ctx := logging.WithRequestID(context.Background(), "req-1")
	logger.DebugContext(ctx, "depuração")
	logger.WarnContext(ctx, "aviso", "password", "p")
	logger.With("tenant", "cms").Info("sem contexto", slog.Group("login", "secret", "s", "email", "lia@example.org"))
	logging.Channel(logger.With("api_key", "k1"), "audit").Error("auditoria", "user", logging.Secret("lia"))
	if got := len(s.debug.lines()); got != 2 {
		t.Fatalf("debug deveria ter 2 linhas:\n%s", s.debug.String())
	}
	if !strings.Contains(s.debug.String(), "request_id=req-1") || !strings.Contains(s.debug.String(), "tenant=cms login.secret=xxxxx login.email=lia@example.org") {
		t.Fatalf("atributos inesperados:\n%s", s.debug.String())
	}
	if lines := s.errs.lines(); len(lines) != 1 || !strings.Contains(lines[0], "password=xxxxx") {
		t.Fatalf("error deveria ter só o aviso, mascarado:\n%s", s.errs.String())
	}
	if !strings.Contains(s.audit.String(), "api_key=xxxxx") || !strings.Contains(s.audit.String(), "user=xxxxx") || strings.Contains(s.errs.String(), "auditoria") {
		t.Fatalf("o canal audit deveria ir só ao destino audit, mascarado:\n%s", s.audit.String())
	}
	all := logging.New(logging.Destination{Handler: s.queries.handler(), AnyChannel: true, Levels: []slog.Level{slog.LevelError}})
	if all.Enabled(ctx, slog.LevelInfo) || !all.Enabled(ctx, slog.LevelError) {
		t.Fatal("Enabled deveria seguir os níveis dos destinos")
	}
}

func TestDestinoEmArquivo(t *testing.T) {
	dir := t.TempDir()
	handler, closer, err := logging.File(dir, "error.log", slog.LevelWarn)
	if err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.Destination{Name: "error", Handler: handler})
	logger.Info("ignorado")
	logger.Error("falhou", "url", "https://lia:segredo@example.org/x")
	closer.Close()
	data, err := os.ReadFile(filepath.Join(dir, "error.log"))
	if err != nil || strings.Contains(string(data), "ignorado") || !strings.Contains(string(data), "https://lia:xxxxx@example.org/x") {
		t.Fatalf("arquivo inesperado %q (%v)", data, err)
	}
}

func TestMascaraEmTexto(t *testing.T) {
	for in, want := range map[string]string{
		"conexão sqlserver://app:abc@host?database=x": "conexão sqlserver://app:xxxxx@host?database=x",
		"q=1&token=abc&password_hash=zz":              "q=1&token=xxxxx&password_hash=xxxxx",
		"sem credenciais":                             "sem credenciais",
	} {
		if got := logging.Mask(in); got != want {
			t.Errorf("Mask(%q) = %q, esperava %q", in, got, want)
		}
	}
}
