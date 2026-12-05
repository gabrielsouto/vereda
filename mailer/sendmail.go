package mailer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Sendmail entrega pelo programa sendmail do sistema, o equivalente ao
// MailTransport do CakePHP, que usa a função mail() do PHP e, com ela, o
// sendmail_path ("sendmail -t -i"). Aqui os destinatários seguem como
// argumentos, inclusive os de Bcc, em vez de serem lidos dos cabeçalhos.
type Sendmail struct {
	// Path é o executável; o padrão é "sendmail", procurado no PATH, que
	// no Linux costuma ser /usr/sbin/sendmail (Postfix, Exim, msmtp...).
	Path string
	// Args são opções extras, como additionalParameters no Cake.
	Args []string
}

func (t Sendmail) Send(ctx context.Context, m *Message) error {
	data, err := m.Bytes()
	if err != nil {
		return err
	}
	recipients := m.Recipients()
	if len(recipients) == 0 {
		return errors.New("mailer: mensagem sem destinatários")
	}
	path := t.Path
	if path == "" {
		path = "sendmail"
	}
	args := append([]string{"-i", "-f", m.From.Email}, t.Args...)
	args = append(append(args, "--"), recipients...)
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("mailer: sendmail: %w: %s", err, msg)
		}
		return fmt.Errorf("mailer: sendmail: %w", err)
	}
	return nil
}
