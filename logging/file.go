package logging

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// File abre (ou cria) o arquivo em modo de acréscimo, como o FileLog do
// Cake. Feche o io.Closer ao encerrar a aplicação.
func File(dir, name string, level slog.Leveler) (slog.Handler, io.Closer, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, nil, err
	}
	w := &lockedWriter{w: f}
	return slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}), f, nil
}

// O TextHandler já serializa as escritas de um mesmo handler; o mutex cobre
// os handlers derivados por WithAttrs, que dividem o arquivo.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
