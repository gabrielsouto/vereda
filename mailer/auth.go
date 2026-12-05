package mailer

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/smtp"
	"net/textproto"
	"slices"
	"strings"
)

// Mecanismos de AUTH, os mesmos do SmtpTransport do CakePHP.
const (
	AuthPlain   = "PLAIN"
	AuthLogin   = "LOGIN"
	AuthXOAuth2 = "XOAUTH2"
)

// supportedAuth está na ordem em que o Cake escolhe pelo anúncio do EHLO.
var supportedAuth = []string{AuthPlain, AuthLogin, AuthXOAuth2}

// ParseAuthType valida o nome do mecanismo; vazio deixa a escolha ao
// servidor.
func ParseAuthType(name string) (string, error) {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if upper == "" || slices.Contains(supportedAuth, upper) {
		return upper, nil
	}
	return "", fmt.Errorf("mailer: mecanismo de AUTH %q não suportado; use %s", name, strings.Join(supportedAuth, ", "))
}

// chooseAuth escolhe como o _parseAuthType do Cake: o configurado, senão o
// primeiro mecanismo suportado que aparece no anúncio AUTH do servidor.
// Vazio significa que o servidor não anunciou nada conhecido.
func chooseAuth(configured, advertised string) string {
	if configured != "" {
		return configured
	}
	for _, mechanism := range supportedAuth {
		if strings.Contains(advertised, mechanism) {
			return mechanism
		}
	}
	return ""
}

// secured repete a proteção do smtp.PlainAuth: credenciais só seguem por
// TLS ou para o próprio computador.
func secured(client *smtp.Client, host string) error {
	if _, tls := client.TLSConnectionState(); tls {
		return nil
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return nil
	}
	return errors.New("mailer: credenciais SMTP exigem TLS")
}

// exchange envia uma linha e confere o código esperado.
func exchange(text *textproto.Conn, expect int, format string, args ...any) (string, error) {
	id, err := text.Cmd(format, args...)
	if err != nil {
		return "", err
	}
	text.StartResponse(id)
	defer text.EndResponse(id)
	_, message, err := text.ReadResponse(expect)
	return message, err
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// auth conduz um mecanismo pela conexão de texto do cliente. O net/smtp
// encerra a sessão quando um AUTH falha; aqui a sessão continua, para que
// o PLAIN recusado possa dar lugar ao LOGIN, como no Cake.
func auth(text *textproto.Conn, mechanism, username, password string) error {
	switch mechanism {
	case AuthPlain:
		_, err := exchange(text, 235, "AUTH PLAIN %s", b64("\x00"+username+"\x00"+password))
		return err
	case AuthLogin:
		if _, err := exchange(text, 334, "AUTH LOGIN"); err != nil {
			return err
		}
		if _, err := exchange(text, 334, "%s", b64(username)); err != nil {
			return fmt.Errorf("usuário recusado: %w", err)
		}
		if _, err := exchange(text, 235, "%s", b64(password)); err != nil {
			return fmt.Errorf("senha recusada: %w", err)
		}
		return nil
	case AuthXOAuth2:
		_, err := exchange(text, 235, "AUTH XOAUTH2 %s", b64("user="+username+"\x01auth=Bearer "+password+"\x01\x01"))
		var protocol *textproto.Error
		if errors.As(err, &protocol) && protocol.Code == 334 {
			// O desafio traz o erro em JSON; a linha vazia encerra a troca.
			_, err = exchange(text, 235, "")
		}
		return err
	}
	return fmt.Errorf("mailer: mecanismo %s não suportado", mechanism)
}

// authenticate segue o _auth do Cake: o mecanismo escolhido ou, sem
// anúncio, PLAIN e depois LOGIN se o PLAIN não for aceito.
func (t SMTP) authenticate(client *smtp.Client, host string) error {
	if err := secured(client, host); err != nil {
		return err
	}
	_, advertised := client.Extension("AUTH")
	mechanism := chooseAuth(strings.ToUpper(t.AuthType), advertised)
	if mechanism != "" {
		if err := auth(client.Text, mechanism, t.Username, t.Password); err != nil {
			return fmt.Errorf("mailer: AUTH %s: %w", mechanism, err)
		}
		return nil
	}
	plainErr := auth(client.Text, AuthPlain, t.Username, t.Password)
	if plainErr == nil {
		return nil
	}
	if err := auth(client.Text, AuthLogin, t.Username, t.Password); err != nil {
		return fmt.Errorf("mailer: AUTH PLAIN e LOGIN: %w", errors.Join(plainErr, err))
	}
	return nil
}
