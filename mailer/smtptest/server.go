// Package smtptest oferece um servidor SMTP de laboratório que guarda as
// mensagens recebidas, para testar entregas reais sem um provedor. Ele não
// oferece STARTTLS; com Credentials, aceita AUTH PLAIN, LOGIN e XOAUTH2 e
// registra cada tentativa. Serve só a testes locais.
package smtptest

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"sync"
)

// Delivery é uma mensagem recebida, com o envelope SMTP.
type Delivery struct {
	From string
	To   []string
	Data []byte
	// Auth é "MECANISMO usuário" da sessão autenticada, ou vazio.
	Auth string
}

// Server aceita conexões SMTP em 127.0.0.1.
type Server struct {
	// Reject decide se um destinatário é recusado; o servidor responde
	// "550 5.1.1" e a mensagem não é entregue.
	Reject func(recipient string) bool
	// OnDelivery é chamado a cada mensagem aceita.
	OnDelivery func(Delivery)
	// Credentials liga o AUTH: usuário e senha (no XOAUTH2, o token).
	Credentials map[string]string
	// Mechanisms são os mecanismos anunciados no EHLO e aceitos. Vazio com
	// Credentials: nada é anunciado e todos são aceitos, como servidores que
	// omitem a linha AUTH.
	Mechanisms []string
	// Silent não anuncia Mechanisms no EHLO, mas continua aceitando só eles.
	Silent bool
	// RequireAuth recusa MAIL FROM com 530 antes da autenticação.
	RequireAuth bool

	listener net.Listener
	mu       sync.Mutex
	received []Delivery
	attempts []string
	conns    map[net.Conn]struct{}
	wg       sync.WaitGroup
}

// Start abre o servidor no endereço informado; "127.0.0.1:0" escolhe uma
// porta livre.
func (s *Server) Start(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.listener = listener
	s.conns = map[net.Conn]struct{}{}
	s.wg.Add(1)
	go s.serve()
	return nil
}

// Addr devolve host:porta do servidor.
func (s *Server) Addr() string { return s.listener.Addr().String() }

// Close encerra o servidor e espera as conexões abertas.
func (s *Server) Close() error {
	err := s.listener.Close()
	s.mu.Lock()
	for conn := range s.conns {
		conn.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
	return err
}

// Deliveries devolve as mensagens aceitas, na ordem de chegada.
func (s *Server) Deliveries() []Delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Delivery(nil), s.received...)
}

// AuthAttempts devolve as tentativas de AUTH, como "PLAIN ana ok" ou
// "LOGIN ana falhou", na ordem.
func (s *Server) AuthAttempts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.attempts...)
}

func (s *Server) accepts(mechanism string) bool {
	if len(s.Mechanisms) == 0 {
		return true
	}
	for _, m := range s.Mechanisms {
		if strings.EqualFold(m, mechanism) {
			return true
		}
	}
	return false
}

func (s *Server) record(attempt string) {
	s.mu.Lock()
	s.attempts = append(s.attempts, attempt)
	s.mu.Unlock()
}

func decode(text string) string {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil {
		return "\x00"
	}
	return string(raw)
}

// authenticate conduz o AUTH e devolve "MECANISMO usuário" quando aceito.
func (s *Server) authenticate(c *textproto.Conn, arg string) string {
	mechanism, initial, _ := strings.Cut(arg, " ")
	mechanism = strings.ToUpper(mechanism)
	if s.Credentials == nil || !s.accepts(mechanism) {
		c.PrintfLine("504 5.5.4 mecanismo %s não suportado", mechanism)
		s.record(mechanism + " recusado")
		return ""
	}
	read := func(prompt string) (string, bool) {
		c.PrintfLine("334 %s", prompt)
		line, err := c.ReadLine()
		return line, err == nil && line != "*"
	}
	var user, secret string
	switch mechanism {
	case "PLAIN":
		if initial == "" {
			var ok bool
			if initial, ok = read(""); !ok {
				return ""
			}
		}
		parts := strings.Split(decode(initial), "\x00")
		if len(parts) == 3 {
			user, secret = parts[1], parts[2]
		}
	case "LOGIN":
		u, ok := read(base64.StdEncoding.EncodeToString([]byte("Username:")))
		if !ok {
			return ""
		}
		p, ok := read(base64.StdEncoding.EncodeToString([]byte("Password:")))
		if !ok {
			return ""
		}
		user, secret = decode(u), decode(p)
	case "XOAUTH2":
		for _, field := range strings.Split(decode(initial), "\x01") {
			if v, ok := strings.CutPrefix(field, "user="); ok {
				user = v
			}
			if v, ok := strings.CutPrefix(field, "auth=Bearer "); ok {
				secret = v
			}
		}
	default:
		c.PrintfLine("504 5.5.4 mecanismo %s não suportado", mechanism)
		s.record(mechanism + " recusado")
		return ""
	}
	if want, ok := s.Credentials[user]; !ok || want != secret || user == "" {
		if mechanism == "XOAUTH2" {
			// Como o Gmail: um desafio com o erro em JSON, depois 535.
			read(base64.StdEncoding.EncodeToString([]byte(`{"status":"401"}`)))
		}
		c.PrintfLine("535 5.7.8 credenciais inválidas")
		s.record(mechanism + " " + user + " falhou")
		return ""
	}
	c.PrintfLine("235 2.7.0 autenticado")
	s.record(mechanism + " " + user + " ok")
	return mechanism + " " + user
}

func (s *Server) serve() {
	defer s.wg.Done()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns[conn] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer func() {
				s.mu.Lock()
				delete(s.conns, conn)
				s.mu.Unlock()
				conn.Close()
			}()
			s.session(textproto.NewConn(conn))
		}()
	}
}

func (s *Server) session(c *textproto.Conn) {
	c.PrintfLine("220 vereda-smtptest pronto")
	var current *Delivery
	var authenticated string
	for {
		line, err := c.ReadLine()
		if err != nil {
			return
		}
		verb, arg, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO":
			c.PrintfLine("250-vereda-smtptest")
			c.PrintfLine("250-8BITMIME")
			if s.Credentials != nil && len(s.Mechanisms) > 0 && !s.Silent {
				c.PrintfLine("250-AUTH %s", strings.Join(s.Mechanisms, " "))
			}
			c.PrintfLine("250 SMTPUTF8")
		case "AUTH":
			if authenticated != "" {
				c.PrintfLine("503 5.5.1 já autenticado")
				continue
			}
			authenticated = s.authenticate(c, arg)
		case "HELO":
			c.PrintfLine("250 vereda-smtptest")
		case "MAIL":
			if s.RequireAuth && authenticated == "" {
				c.PrintfLine("530 5.7.0 autenticação exigida")
				continue
			}
			current = &Delivery{From: address(arg), Auth: authenticated}
			c.PrintfLine("250 2.1.0 ok")
		case "RCPT":
			if current == nil {
				c.PrintfLine("503 5.5.1 MAIL primeiro")
				continue
			}
			rcpt := address(arg)
			if s.Reject != nil && s.Reject(rcpt) {
				c.PrintfLine("550 5.1.1 caixa %s inexistente", rcpt)
				continue
			}
			current.To = append(current.To, rcpt)
			c.PrintfLine("250 2.1.5 ok")
		case "DATA":
			if current == nil || len(current.To) == 0 {
				c.PrintfLine("503 5.5.1 RCPT primeiro")
				continue
			}
			c.PrintfLine("354 termine com <CRLF>.<CRLF>")
			data, err := readData(c.Reader.R)
			if err != nil {
				return
			}
			current.Data = data
			s.mu.Lock()
			s.received = append(s.received, *current)
			s.mu.Unlock()
			if s.OnDelivery != nil {
				s.OnDelivery(*current)
			}
			current = nil
			c.PrintfLine("250 2.0.0 aceita")
		case "RSET":
			current = nil
			c.PrintfLine("250 2.0.0 ok")
		case "NOOP":
			c.PrintfLine("250 2.0.0 ok")
		case "QUIT":
			c.PrintfLine("221 2.0.0 até logo")
			return
		default:
			c.PrintfLine("502 5.5.2 comando %s não implementado", verb)
		}
	}
}

// readData lê até a linha com um ponto, desfaz o dot-stuffing e preserva
// os CRLF da mensagem.
func readData(r *bufio.Reader) ([]byte, error) {
	var out []byte
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimRight(string(line), "\r\n")
		if trimmed == "." {
			return out, nil
		}
		if strings.HasPrefix(trimmed, ".") {
			line = line[1:]
		}
		out = append(out, line...)
	}
}

func address(arg string) string {
	_, value, ok := strings.Cut(arg, ":")
	if !ok {
		return ""
	}
	value = strings.TrimSpace(value)
	if end := strings.Index(value, ">"); strings.HasPrefix(value, "<") && end > 0 {
		value = value[1:end]
	}
	return value
}

// ErrNoDelivery indica que nenhuma mensagem chegou.
var ErrNoDelivery = errors.New("smtptest: nenhuma mensagem recebida")

// Last devolve a última mensagem aceita.
func (s *Server) Last() (Delivery, error) {
	list := s.Deliveries()
	if len(list) == 0 {
		return Delivery{}, ErrNoDelivery
	}
	return list[len(list)-1], nil
}

func (d Delivery) String() string {
	return fmt.Sprintf("%s -> %s (%d bytes)", d.From, strings.Join(d.To, ", "), len(d.Data))
}
