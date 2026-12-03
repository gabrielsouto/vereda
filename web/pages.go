package web

import (
	"bytes"
	"maps"

	"github.com/gabrielsouto/vereda/view"
)

// Page cadastra um template público com seus dados e seus validadores.
// Atualize os validadores quando mudar o conteúdo ou a aparência da página.
type Page struct {
	Template   string
	Theme      string
	Data       any
	Validators CacheValidators
}

// Pages monta uma action que consulta um catálogo fixo pelo parâmetro de rota.
// O valor recebido só escolhe uma entrada registrada.
func Pages(v *view.View, param string, pages map[string]Page) ControllerAction {
	catalog := maps.Clone(pages)
	return func(current *ControllerRequest) (Presenter, error) {
		page, ok := catalog[current.Request.PathValue(param)]
		if !ok {
			return nil, ErrNotFound
		}
		headers := current.Response.Header
		headers.Set("Content-Type", "text/html; charset=utf-8")
		headers.Set("Cache-Control", "public, no-cache")
		page.Validators.Apply(headers)
		return func(current *ControllerRequest) error {
			var body bytes.Buffer
			if err := v.RenderTheme(&body, current.Request, page.Theme, page.Template, page.Data); err != nil {
				return err
			}
			current.Response.Body = body.Bytes()
			return nil
		}, nil
	}
}
