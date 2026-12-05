package mailer

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/smtp"
	"sync"
	"time"
)

// Transport entrega uma mensagem, como um EmailTransport do CakePHP.
type Transport interface {
	Send(ctx context.Context, m *Message) error
}

// TransportFunc adapta uma função a Transport.
type TransportFunc func(context.Context, *Message) error

func (f TransportFunc) Send(ctx context.Context, m *Message) error { return f(ctx, m) }

// Memory guarda as mensagens enviadas, para testes, como o
// TestEmailTransport usado por EmailTrait no CakePHP. Com Err, cada envio
// falha com esse erro e nada é guardado.
type Memory struct {
	Err  error
	mu   sync.Mutex
	sent []Message
}

func (t *Memory) Send(ctx context.Context, m *Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if t.Err != nil {
		return t.Err
	}
	if _, err := m.Bytes(); err != nil {
		return err
	}
	copy := *m
	t.mu.Lock()
	t.sent = append(t.sent, copy)
	t.mu.Unlock()
	return nil
}

// Messages devolve as mensagens enviadas, na ordem do envio.
func (t *Memory) Messages() []Message {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Message(nil), t.sent...)
}

// Reset descarta as mensagens guardadas.
func (t *Memory) Reset() {
	t.mu.Lock()
	t.sent = nil
	t.mu.Unlock()
}

// Debug escreve a mensagem completa em W sem entregá-la, como o
// DebugTransport do CakePHP.
type Debug struct{ W io.Writer }

func (t Debug) Send(_ context.Context, m *Message) error {
	data, err := m.Bytes()
	if err != nil {
		return err
	}
	_, err = t.W.Write(data)
	return err
}

// SMTP entrega pelo protocolo SMTP, como o SmtpTransport do CakePHP.
type SMTP struct {
	// Addr é host:porta do servidor.
	Addr string
	// Hello é o nome enviado no EHLO, como 'client' no Cake.
	Hello string
	// Username e Password ativam o AUTH. Como no Cake, o mecanismo é
	// AuthType ou o primeiro de PLAIN, LOGIN e XOAUTH2 anunciado pelo
	// servidor; sem anúncio, tenta PLAIN e depois LOGIN. No XOAUTH2,
	// Password é o token de acesso. As credenciais só seguem por TLS ou
	// para localhost.
	Username, Password string
	AuthType           string
	// RequireTLS recusa servidores sem STARTTLS, como 'tls' => true no
	// Cake. Sem ele, STARTTLS é usado quando o servidor o oferece.
	RequireTLS bool
	TLSConfig  *tls.Config
	// Timeout limita a conexão e cada comando; o padrão é 30 segundos.
	Timeout time.Duration
}

// RecipientError informa um destinatário recusado pelo servidor.
type RecipientError struct {
	Address string
	Err     error
}

func (e *RecipientError) Error() string {
	return fmt.Sprintf("mailer: destinatário %s recusado: %v", e.Address, e.Err)
}

func (e *RecipientError) Unwrap() error { return e.Err }

func (t SMTP) Send(ctx context.Context, m *Message) error {
	if _, err := ParseAuthType(t.AuthType); err != nil {
		return err
	}
	data, err := m.Bytes()
	if err != nil {
		return err
	}
	timeout := t.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", t.Addr)
	if err != nil {
		return fmt.Errorf("mailer: conexão SMTP: %w", err)
	}
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	defer stop()
	host, _, _ := net.SplitHostPort(t.Addr)
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("mailer: SMTP: %w", err)
	}
	defer client.Close()
	if err := t.deliver(client, host, m, data); err != nil {
		if ctx.Err() != nil {
			return errors.Join(ctx.Err(), err)
		}
		return err
	}
	return nil
}

func (t SMTP) deliver(client *smtp.Client, host string, m *Message, data []byte) error {
	hello := t.Hello
	if hello == "" {
		hello = "localhost"
	}
	if err := client.Hello(hello); err != nil {
		return fmt.Errorf("mailer: EHLO: %w", err)
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		config := t.TLSConfig
		if config == nil {
			config = &tls.Config{ServerName: host}
		}
		if err := client.StartTLS(config); err != nil {
			return fmt.Errorf("mailer: STARTTLS: %w", err)
		}
	} else if t.RequireTLS {
		return errors.New("mailer: o servidor SMTP não oferece STARTTLS")
	}
	if t.Username != "" {
		if err := t.authenticate(client, host); err != nil {
			return err
		}
	}
	if err := client.Mail(m.From.Email); err != nil {
		return fmt.Errorf("mailer: MAIL FROM: %w", err)
	}
	for _, rcpt := range m.Recipients() {
		if err := client.Rcpt(rcpt); err != nil {
			return &RecipientError{Address: rcpt, Err: err}
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("mailer: DATA: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("mailer: DATA: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mailer: mensagem recusada: %w", err)
	}
	return client.Quit()
}
