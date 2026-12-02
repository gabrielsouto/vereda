package view

import "html/template"

// Flash é uma mensagem para a próxima tela, como $this->Flash->success() no Cake.
// Kind é o nome do elemento: "success" ou "error".
type Flash struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// render segue templates/element/flash/{success,error}.php do esqueleto do Cake.
func renderFlashes(flashes []Flash) template.HTML {
	var out string
	for _, f := range flashes {
		semicolon := ""
		if f.Kind == "error" {
			semicolon = ";" // o elemento de erro do esqueleto termina o onclick com ";"
		}
		out += `<div class="message ` + esc(f.Kind) + `" onclick="this.classList.add('hidden')` + semicolon + `">` + esc(f.Message) + `</div>`
	}
	return template.HTML(out)
}
