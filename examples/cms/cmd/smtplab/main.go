// Servidor SMTP de laboratório. Grava cada mensagem aceita em NNN.eml e o
// envelope em NNN.json na pasta informada, e recusa com 550 os destinatários
// que começam com o prefixo de --reject. Escreve "listening host:porta" ao
// ficar pronto e para com Ctrl+C ou ao fechar a entrada padrão.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gabrielsouto/vereda/mailer/smtptest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "endereço de escuta")
	dir := flag.String("dir", "smtplab", "pasta das mensagens recebidas")
	reject := flag.String("reject", "recusar", "prefixo de destinatários recusados; vazio aceita todos")
	flag.Parse()
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var mu sync.Mutex
	count := 0
	server := &smtptest.Server{
		Reject: func(rcpt string) bool { return *reject != "" && strings.HasPrefix(rcpt, *reject) },
		OnDelivery: func(d smtptest.Delivery) {
			mu.Lock()
			defer mu.Unlock()
			count++
			base := filepath.Join(*dir, fmt.Sprintf("%03d", count))
			envelope, _ := json.Marshal(map[string]any{"from": d.From, "to": d.To})
			os.WriteFile(base+".json", envelope, 0o644)
			// A mensagem é gravada por último: o .eml indica a entrega completa.
			os.WriteFile(base+".eml", d.Data, 0o644)
		},
	}
	if err := server.Start(*addr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("listening " + server.Addr())
	stop := make(chan struct{}, 2)
	go func() { io.Copy(io.Discard, os.Stdin); stop <- struct{}{} }()
	go func() {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt)
		<-signals
		stop <- struct{}{}
	}()
	<-stop
	server.Close()
}
