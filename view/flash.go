package view

import (
	"bytes"
	"html/template"
)

// Flash é uma mensagem para a próxima tela, como $this->Flash->success() no Cake.
// Kind seleciona default, success, error, warning ou info.
type Flash struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// FlashKind normaliza o tipo padrão e aceita os elementos do esqueleto.
func FlashKind(kind string) (string, bool) {
	switch kind {
	case "", "default":
		return "default", true
	case "success", "error", "warning", "info":
		return kind, true
	default:
		return "", false
	}
}

func renderFlashElements(t *template.Template, flashes []Flash) (template.HTML, error) {
	var body bytes.Buffer
	for _, f := range flashes {
		kind, known := FlashKind(f.Kind)
		if !known {
			kind = f.Kind
		} else if name := "element/flash/" + kind; t.Lookup(name) != nil {
			if err := t.ExecuteTemplate(&body, name, f); err != nil {
				return "", err
			}
			continue
		}
		class, semicolon := "message", ";"
		if kind != "default" && kind != "info" {
			class += " " + esc(kind)
		}
		if kind == "success" || !known {
			semicolon = ""
		}
		body.WriteString(`<div class="` + class + `" onclick="this.classList.add('hidden')` + semicolon + `">` + esc(f.Message) + `</div>`)
	}
	return template.HTML(body.String()), nil
}
