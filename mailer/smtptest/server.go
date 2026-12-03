// Package smtptest oferece um servidor SMTP de laboratório que guarda as
// mensagens recebidas, para testar entregas reais sem um provedor. Ele não
// oferece STARTTLS nem AUTH e serve só a testes locais.
package smtptest

import (
	"bufio"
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
}

// Server aceita conexões SMTP em 127.0.0.1.
type Server struct {
	// Reject decide se um destinatário é recusado; o servidor responde
	// "550 5.1.1" e a mensagem não é entregue.
	Reject func(recipient string) bool
	// OnDelivery é chamado a cada mensagem aceita.
	OnDelivery func(Delivery)

	listener net.Listener
	mu       sync.Mutex
	received []Delivery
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
			c.PrintfLine("250 SMTPUTF8")
		case "HELO":
			c.PrintfLine("250 vereda-smtptest")
		case "MAIL":
			current = &Delivery{From: address(arg)}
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
