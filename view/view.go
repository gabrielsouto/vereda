// Package view renderiza templates HTML dentro de um layout, como a camada View do CakePHP.
//
// A organização segue o Cake: templates/layout/default.html é o layout e
// templates/<Controlador>/<ação>.html é o template de cada action. Um template
// define os blocos "title" e "content", que o layout busca com {{template}},
// como $this->assign('title') e $this->fetch('content'). O html/template
// escapa os valores de acordo com o contexto, o papel do h() nos templates PHP.
package view

import (
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const layout = "layout/default.html"

type View struct {
	pages map[string]*template.Template
}

// New lê o layout e todos os templates de fsys. Cada template é combinado ao
// layout uma única vez, na inicialização.
func New(fsys fs.FS) (*View, error) {
	return NewWithHelpers(fsys, nil)
}

// NewWithHelpers acrescenta funções da aplicação aos helpers padrão de View.
func NewWithHelpers(fsys fs.FS, funcs template.FuncMap) (*View, error) {
	v := &View{pages: map[string]*template.Template{}}
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == layout || path.Ext(name) != ".html" {
			return err
		}
		t, err := template.New(path.Base(layout)).Funcs(funcs).Funcs(helperStubs).ParseFS(fsys, layout, name)
		if err != nil {
			return fmt.Errorf("view: %s: %w", name, err)
		}
		v.pages[strings.TrimSuffix(name, ".html")] = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

// Has informa se existe o template, por exemplo "Articles/index".
func (v *View) Has(name string) bool {
	_, ok := v.pages[name]
	return ok
}

// Render executa o template dentro do layout. Os helpers recebem a requisição
// atual, como os helpers do Cake leem o request da View, e as mensagens Flash
// que o layout deve mostrar.
func (v *View) Render(w io.Writer, r *http.Request, name string, data any, flashes ...Flash) error {
	page, ok := v.pages[name]
	if !ok {
		return fmt.Errorf("view: template %q não encontrado", name)
	}
	t, err := page.Clone()
	if err != nil {
		return err
	}
	t.Funcs(helpers(r, flashes))
	return t.ExecuteTemplate(w, path.Base(layout), data)
}
