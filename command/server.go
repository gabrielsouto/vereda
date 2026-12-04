package command

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/gabrielsouto/vereda/console"
)

// Server registra o servidor HTTP de desenvolvimento para o handler da
// aplicação. O handler só é montado na execução, após validar os argumentos.
func Server(app *console.Program, address string, handler func(context.Context) (http.Handler, error)) error {
	return ServerWithSetup(app, address, func(ctx context.Context) (http.Handler, func() error, error) {
		h, err := handler(ctx)
		return h, nil, err
	})
}

// ServerWithSetup também fecha os recursos da aplicação após encerrar o
// servidor ou caso a porta escolhida não possa ser aberta.
func ServerWithSetup(app *console.Program, address string, setup func(context.Context) (http.Handler, func() error, error)) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	return app.Register(console.Command{
		Name: "server", Summary: "Inicia o servidor HTTP de desenvolvimento.",
		Options: []console.Option{
			{Name: "host", Short: "H", Default: host, Help: "Endereço de escuta"},
			{Name: "port", Short: "p", Default: port, Help: "Porta de escuta, ou 0 para seleção automática"},
		},
		Run: func(ctx context.Context, i *console.Invocation) (err error) {
			port, err := strconv.ParseUint(i.Option("port"), 10, 16)
			if err != nil {
				return fmt.Errorf("--port exige uma porta entre 0 e 65535: %w", err)
			}
			h, closeApp, err := setup(ctx)
			if closeApp != nil {
				defer func() { err = errors.Join(err, closeApp()) }()
			}
			if err != nil {
				return err
			}
			addr := net.JoinHostPort(i.Option("host"), strconv.FormatUint(port, 10))
			listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
			if err != nil {
				return err
			}
			defer listener.Close()
			if _, err := fmt.Fprintf(i.Out(), "Servidor em http://%s/\n", listener.Addr()); err != nil {
				return err
			}
			return serve(ctx, listener, h)
		},
	})
}

func serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	shutdown := make(chan error, 1)
	stop := context.AfterFunc(ctx, func() {
		bounded, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := server.Shutdown(bounded)
		if err != nil {
			_ = server.Close()
		}
		shutdown <- err
	})
	err := server.Serve(listener)
	if !stop() {
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		err = errors.Join(err, <-shutdown)
	}
	return err
}
