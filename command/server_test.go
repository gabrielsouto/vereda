package command_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/command"
	"github.com/gabrielsouto/vereda/console"
)

func TestServidorDeDesenvolvimento(t *testing.T) {
	app := console.New("app")
	if err := command.Server(app, "127.0.0.1:8080", func(context.Context) (http.Handler, error) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte("pauta"))
		}), nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	reader, writer := io.Pipe()
	defer reader.Close()
	done := make(chan int, 1)
	go func() {
		code := app.Execute(ctx, []string{"server", "-H", "127.0.0.1", "-p=0", "-v"}, console.Streams{Out: writer})
		writer.Close()
		done <- code
	}()
	stopRead := context.AfterFunc(ctx, func() { reader.Close() })
	defer stopRead()
	output := bufio.NewReader(reader)
	if line, err := output.ReadString('\n'); err != nil || !strings.Contains(line, "webroot") {
		t.Fatalf("raiz: %q (%v)", line, err)
	}
	line, err := output.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "Servidor em http://127.0.0.1:") {
		t.Fatalf("endereço: %q (%v)", line, err)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	target := strings.TrimSpace(strings.TrimPrefix(line, "Servidor em "))
	res, err := client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || res.StatusCode != http.StatusOK || string(body) != "pauta" {
		t.Fatalf("HTTP: %d %q (%v)", res.StatusCode, body, err)
	}
	cancel()
	if code := <-done; code != console.ExitOK {
		t.Fatalf("cancelamento: código %d", code)
	}
	if res, err := client.Get(target); err == nil {
		res.Body.Close()
		t.Fatal("o listener continuou aberto")
	}
}

func TestVersaoEOpcoesDeConsole(t *testing.T) {
	run := program(t, command.Version)
	if code, out, _ := run("", "version", "-q"); code != 0 || out != "" {
		t.Fatalf("version -q: %d %q", code, out)
	}
	if code, out, _ := run("", "completion", "options", "version"); code != 0 || out != "--help -h --quiet -q --verbose -v\n" {
		t.Fatalf("opções de version: %d %q", code, out)
	}
	code, out, errs := run("", "version", "-v")
	if code != console.ExitOK || !strings.Contains(out, "\nGo: go") || errs != "" {
		t.Fatalf("version -v: %d %q %q", code, out, errs)
	}
	if code, out, _ := run("", "version", "-h"); code != console.ExitOK || !strings.Contains(out, "--verbose, -v") {
		t.Fatalf("version -h: %d %q", code, out)
	}
	if code, out, _ := run("", "completion", "version", "-v"); code != console.ExitOK || out != "-v\n" {
		t.Fatalf("completion version -v: %d %q", code, out)
	}
}

func TestServidorExternoNaoAbreAplicacaoGo(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "runner inexistente")
	t.Setenv("FRANKENPHP", missing)
	t.Setenv("PHP", missing)
	run := program(t, func(app *console.Program) error {
		return command.Server(app, "127.0.0.1:0", func(context.Context) (http.Handler, error) {
			t.Fatal("runner externo abriu o handler Go")
			return nil, nil
		})
	})
	if code, _, diagnostic := run("", "server", "-d", dir, "-I", "php.ini"); code != console.ExitError || !strings.Contains(diagnostic, "index.php") {
		t.Fatalf("raiz sem index.php: %d %s", code, diagnostic)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.php"), []byte("<?php"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{{"-I", "php.ini"}, {"-f"}, {"-f", "-I", "php.ini"}} {
		code, out, diagnostic := run("", append([]string{"server", "-q", "-d", dir}, flags...)...)
		if code != console.ExitError || out != "" || !strings.Contains(diagnostic, filepath.Base(missing)) {
			t.Fatalf("%v: %d, %q, %q", flags, code, out, diagnostic)
		}
	}
}

func TestServidorFechaServicosQuandoPortaJaEstaEmUso(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	closed := false
	run := program(t, func(app *console.Program) error {
		return command.ServerWithSetup(app, listener.Addr().String(), func(context.Context) (http.Handler, func() error, error) {
			return http.NewServeMux(), func() error {
				closed = true
				return nil
			}, nil
		})
	})
	if code, _, _ := run("", "server"); code != console.ExitError || !closed {
		t.Fatalf("porta ocupada: código %d, serviço fechado %t", code, closed)
	}
}
