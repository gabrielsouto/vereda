package mailer_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gabrielsouto/vereda/mailer"
	"github.com/gabrielsouto/vereda/mailer/smtptest"
)

type authCase struct {
	name       string
	mechanisms []string
	silent     bool
	authType   string
	secret     string
}

var credentials = map[string]string{"ana": "segredo", "bot": "token-de-acesso"}

var authCases = []authCase{
	{name: "anuncia LOGIN e PLAIN", mechanisms: []string{"LOGIN", "PLAIN"}, secret: "segredo"},
	{name: "anuncia só LOGIN", mechanisms: []string{"LOGIN"}, secret: "segredo"},
	{name: "anuncia XOAUTH2", mechanisms: []string{"XOAUTH2"}, secret: "token-de-acesso"},
	{name: "sem anúncio aceita só LOGIN", mechanisms: []string{"LOGIN"}, silent: true, secret: "segredo"},
	{name: "LOGIN configurado", mechanisms: []string{"PLAIN", "LOGIN"}, authType: "LOGIN", secret: "segredo"},
	{name: "XOAUTH2 configurado", mechanisms: []string{"PLAIN", "XOAUTH2"}, authType: "XOAUTH2", secret: "token-de-acesso"},
	{name: "senha errada", mechanisms: []string{"PLAIN"}, secret: "errada"},
	{name: "token inválido", mechanisms: []string{"XOAUTH2"}, secret: "vencido"},
}

func (c authCase) user() string {
	if c.secret == "token-de-acesso" || c.secret == "vencido" {
		return "bot"
	}
	return "ana"
}

// authResult é o que o laboratório viu: as tentativas de AUTH e se a
// mensagem foi entregue (o servidor exige autenticação).
type authResult struct {
	Attempts  []string `json:"attempts"`
	Delivered bool     `json:"delivered"`
}

func runAuthCase(t *testing.T, c authCase, send func(addr string) error) authResult {
	t.Helper()
	server := &smtptest.Server{Credentials: credentials, Mechanisms: c.mechanisms, Silent: c.silent, RequireAuth: true}
	if err := server.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	err := send(server.Addr())
	delivered := len(server.Deliveries()) == 1
	if delivered != (err == nil) {
		t.Fatalf("%s: entrega %t com erro %v", c.name, delivered, err)
	}
	attempts := server.AuthAttempts()
	if attempts == nil {
		attempts = []string{}
	}
	return authResult{Attempts: attempts, Delivered: delivered}
}

func goAuth(t *testing.T, c authCase) authResult {
	return runAuthCase(t, c, func(addr string) error {
		m := &mailer.Mailer{From: mailer.Addr("cms@example.org", ""), Transport: mailer.SMTP{
			Addr: addr, Hello: "cms.localhost", Username: c.user(), Password: c.secret, AuthType: c.authType, Timeout: 5 * time.Second,
		}}
		msg := m.New()
		msg.To = []mailer.Address{mailer.Addr("lia@example.org", "")}
		msg.Subject, msg.Text = "AUTH", "corpo"
		return m.Send(t.Context(), msg)
	})
}

// caFile cria um certificado qualquer: o Socket do Cake exige um arquivo
// de CA para montar o contexto, mesmo sem TLS.
func caFile(t *testing.T) string {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "vereda-lab"},
		NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestAuthComoCake confere a escolha do mecanismo e a troca de AUTH. Com
// VEREDA_CAKE_PHP (executável) e VEREDA_CAKE_APP (instalação CakePHP), o
// SmtpTransport do Cake passa pelos mesmos casos e o laboratório precisa ver
// as mesmas tentativas.
func TestAuthComoCake(t *testing.T) {
	expected := map[string]authResult{
		"anuncia LOGIN e PLAIN":       {[]string{"PLAIN ana ok"}, true},
		"anuncia só LOGIN":            {[]string{"LOGIN ana ok"}, true},
		"anuncia XOAUTH2":             {[]string{"XOAUTH2 bot ok"}, true},
		"sem anúncio aceita só LOGIN": {[]string{"PLAIN recusado", "LOGIN ana ok"}, true},
		"LOGIN configurado":           {[]string{"LOGIN ana ok"}, true},
		"XOAUTH2 configurado":         {[]string{"XOAUTH2 bot ok"}, true},
		"senha errada":                {[]string{"PLAIN ana falhou"}, false},
		"token inválido":              {[]string{"XOAUTH2 bot falhou"}, false},
	}
	php, app := os.Getenv("VEREDA_CAKE_PHP"), os.Getenv("VEREDA_CAKE_APP")
	var ca, fixture string
	if php != "" {
		ca = caFile(t)
		var err error
		if fixture, err = filepath.Abs(filepath.Join("..", "reference", "cake-standard", "smtp-auth-fixture.php")); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range authCases {
		got := goAuth(t, c)
		if !reflect.DeepEqual(got, expected[c.name]) {
			t.Errorf("%s: Go %+v, esperado %+v", c.name, got, expected[c.name])
		}
		if php == "" {
			continue
		}
		cake := runAuthCase(t, c, func(addr string) error {
			host, port, _ := net.SplitHostPort(addr)
			authType := c.authType
			if authType == "" {
				authType = "-"
			}
			cmd := exec.CommandContext(t.Context(), php, fixture, host, port, authType, c.user(), c.secret, ca)
			cmd.Dir = app
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("%s: %v\n%s", c.name, err, out)
			}
			if line := strings.TrimSpace(string(out)); line != "ok" {
				return fmt.Errorf("%s", line)
			}
			return nil
		})
		if !reflect.DeepEqual(got, cake) {
			gj, _ := json.Marshal(got)
			cj, _ := json.Marshal(cake)
			t.Errorf("%s: Go %s, CakePHP %s", c.name, gj, cj)
		}
	}
}

func TestAuthTypeInvalido(t *testing.T) {
	m := &mailer.Mailer{From: mailer.Addr("cms@example.org", ""), Transport: mailer.SMTP{Addr: "127.0.0.1:1", Username: "a", Password: "b", AuthType: "CRAM-MD5"}}
	msg := m.New()
	msg.To = []mailer.Address{mailer.Addr("lia@example.org", "")}
	msg.Text = "x"
	if err := m.Send(t.Context(), msg); err == nil || !strings.Contains(err.Error(), "CRAM-MD5") {
		t.Fatalf("mecanismo inválido: %v", err)
	}
}

// TestMain deixa o próprio binário de teste fazer o papel do sendmail.
func TestMain(m *testing.M) {
	if out := os.Getenv("VEREDA_FAKE_SENDMAIL"); out != "" {
		data, _ := readAllStdin()
		record := map[string]any{"args": os.Args[1:], "data": string(data)}
		raw, _ := json.Marshal(record)
		_ = os.WriteFile(out, raw, 0o600)
		if strings.Contains(string(data), "falhar") {
			fmt.Fprintln(os.Stderr, "sendmail: fila cheia")
			os.Exit(75)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func readAllStdin() ([]byte, error) {
	var out []byte
	buf := make([]byte, 4096)
	for {
		n, err := os.Stdin.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			return out, nil
		}
	}
}

func TestSendmail(t *testing.T) {
	record := filepath.Join(t.TempDir(), "sendmail.json")
	t.Setenv("VEREDA_FAKE_SENDMAIL", record)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	m := profile(mailer.Sendmail{Path: exe, Args: []string{"-odb"}})
	msg := compose(t, m)
	if err := m.Send(t.Context(), msg); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Args []string `json:"args"`
		Data string   `json:"data"`
	}
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := append([]string{"-i", "-f", "cms@example.org", "-odb", "--"}, msg.Recipients()...)
	if !reflect.DeepEqual(got.Args, want) {
		t.Fatalf("argumentos %v, esperado %v", got.Args, want)
	}
	back, err := mailer.Parse([]byte(got.Data))
	if err != nil || back.Subject != msg.Subject || len(back.Attachments) != 2 || strings.Contains(got.Data, "arquivo@example.org") {
		t.Fatalf("mensagem entregue ao sendmail: %v\n%s", err, got.Data)
	}
	failing := compose(t, m)
	failing.Text = "falhar"
	if err := m.Send(t.Context(), failing); err == nil || !strings.Contains(err.Error(), "fila cheia") {
		t.Fatalf("falha do sendmail: %v", err)
	}
}
