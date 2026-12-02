package cadastro

import (
	"embed"
	"net/http"
)

//go:embed ui/index.html ui/cadastro.css ui/cadastro.js
var tela embed.FS

func registrarTela(mux *http.ServeMux) {
	for _, arq := range []struct{ rota, arquivo, tipo string }{
		{"/{$}", "index.html", "text/html"},
		{"/cadastro.css", "cadastro.css", "text/css"},
		{"/cadastro.js", "cadastro.js", "text/javascript"},
	} {
		conteudo, err := tela.ReadFile("ui/" + arq.arquivo)
		if err != nil {
			panic(err) // Os três arquivos fazem parte do executável.
		}
		mux.HandleFunc("GET "+arq.rota, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", arq.tipo+"; charset=utf-8")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Write(conteudo)
		})
	}
}
