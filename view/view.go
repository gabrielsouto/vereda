// Package view renderiza templates HTML dentro de um layout, como a camada View do CakePHP.
//
// A organização segue o Cake: templates/layout/default.html é o layout e
// templates/<Controlador>/<ação>.html é o template de cada action. Um template
// define os blocos "title" e "content", que o layout busca com {{template}},
// como $this->assign('title') e $this->fetch('content'). O html/template
// escapa os valores de acordo com o contexto, o papel do h() nos templates PHP.
package view

import (
	"context"
	"github.com/gabrielsouto/vereda/telemetry"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"
)

const layout = "layout/default.html"

type View struct {
	pages  map[string]*template.Template
	themes map[string]map[string]*template.Template
	cells  map[string]Cell
}

// Config reúne os helpers, Cells e sistemas de arquivos dos temas registrados.
// Cada tema usa os mesmos caminhos relativos dos templates da aplicação.
type Config struct {
	Helpers template.FuncMap
	Cells   map[string]Cell
	Themes  map[string]fs.FS
	// Layouts associa nome da página ao nome do layout, sem .html.
	// Por exemplo, "Error/error500": "error" usa layout/error.html.
	Layouts map[string]string
	// Page restringe a compilação a uma página, mantendo layouts e includes.
	Page string
}

// New lê o layout e todos os templates de fsys. Cada template é combinado ao
// layout uma única vez, na inicialização.
func New(fsys fs.FS) (*View, error) {
	return NewWithHelpers(fsys, nil)
}

// NewWithHelpers acrescenta funções da aplicação aos helpers padrão de View.
func NewWithHelpers(fsys fs.FS, funcs template.FuncMap) (*View, error) {
	return NewConfigured(fsys, Config{Helpers: funcs})
}

// NewConfigured compila os templates base e cada tema antes de servir requisições.
func NewConfigured(fsys fs.FS, config Config) (*View, error) {
	base, err := readTemplates(fsys)
	if err != nil {
		return nil, err
	}
	if config.Page != "" {
		if err := selectPage(base, config.Page); err != nil {
			return nil, err
		}
	}
	funcs := make(template.FuncMap)
	for name, call := range Filters {
		funcs[name] = call
	}
	for name, call := range config.Helpers {
		funcs[name] = call
	}
	funcs["cell"] = func(string) (any, error) { return nil, nil } // Substituída ao renderizar.
	pages, err := compilePages(base, funcs, config.Layouts)
	if err != nil {
		return nil, err
	}
	v := &View{pages: pages, themes: make(map[string]map[string]*template.Template), cells: make(map[string]Cell)}
	for name, load := range config.Cells {
		if load == nil {
			return nil, fmt.Errorf("view: Cell %q sem carregador", name)
		}
		v.cells[name] = load
	}
	for name, dir := range config.Themes {
		if name == "" || dir == nil {
			return nil, fmt.Errorf("view: tema inválido %q", name)
		}
		overrides, err := readTemplates(dir)
		if err != nil {
			return nil, fmt.Errorf("view: tema %q: %w", name, err)
		}
		for file, source := range base {
			if _, exists := overrides[file]; !exists {
				overrides[file] = source
			}
		}
		if config.Page != "" {
			if err := selectPage(overrides, config.Page); err != nil {
				return nil, fmt.Errorf("view: tema %q: %w", name, err)
			}
		}
		v.themes[name], err = compilePages(overrides, funcs, config.Layouts)
		if err != nil {
			return nil, fmt.Errorf("view: tema %q: %w", name, err)
		}
	}
	return v, nil
}

func selectPage(files map[string]string, page string) error {
	name := strings.TrimSuffix(page, ".html") + ".html"
	if _, exists := files[name]; !exists || !isPage(name) {
		return fmt.Errorf("view: página %q não encontrada", page)
	}
	for file := range files {
		if file != name && isPage(file) {
			delete(files, file)
		}
	}
	return nil
}

func isPage(file string) bool {
	switch section, _, _ := strings.Cut(file, "/"); section {
	case "layout", "element", "cell", "email":
		return false
	default:
		return true
	}
}

func readTemplates(fsys fs.FS) (map[string]string, error) {
	files := make(map[string]string)
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(name) != ".html" {
			return err
		}
		source, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		files[name] = string(source)
		return nil
	})
	return files, err
}

func compilePages(files map[string]string, funcs template.FuncMap, layouts map[string]string) (map[string]*template.Template, error) {
	pages := make(map[string]*template.Template)
	base := template.New(path.Base(layout)).Funcs(funcs).Funcs(helperStubs)
	if _, err := base.Parse(navigationTemplates); err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasPrefix(name, "element/") && !strings.HasPrefix(name, "cell/") {
			continue
		}
		part := base.New(strings.TrimSuffix(name, ".html"))
		if _, err := part.Parse(files[name]); err != nil {
			return nil, fmt.Errorf("view: %s: %w", name, err)
		}
	}
	frames := make(map[string]*template.Template)
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if !isPage(file) {
			continue
		}
		name := strings.TrimSuffix(file, ".html")
		frame := layout
		if selected := layouts[name]; selected != "" {
			frame = "layout/" + selected + ".html"
		}
		shared := frames[frame]
		if shared == nil {
			source, ok := files[frame]
			if !ok {
				return nil, fmt.Errorf("view: layout %s não encontrado para %s", frame, file)
			}
			var err error
			shared, err = base.Clone()
			if err != nil {
				return nil, err
			}
			if _, err := shared.Parse(source); err != nil {
				return nil, fmt.Errorf("view: %s: %w", frame, err)
			}
			frames[frame] = shared
		}
		t, err := shared.Clone()
		if err != nil {
			return nil, err
		}
		if _, err := t.New(name).Parse(files[file]); err != nil {
			return nil, fmt.Errorf("view: %s: %w", file, err)
		}
		if err := defaultBlocks(t, name); err != nil {
			return nil, fmt.Errorf("view: %s: %w", file, err)
		}
		pages[name] = t
	}
	return pages, nil
}

// defaultBlocks dá à página os blocos que ela não definiu, como no CakePHP:
// $this->fetch('title') devolve vazio quando a view não o atribui, e o corpo
// da view é o conteúdo do layout. Assim uma página com apenas
// "<p>{{.name}}</p>" é válida e aparece dentro do layout.
func defaultBlocks(t *template.Template, name string) error {
	if t.Lookup("content") == nil {
		if _, err := t.New("content").Parse(`{{template "` + name + `" .}}`); err != nil {
			return err
		}
	}
	if t.Lookup("title") == nil {
		if _, err := t.New("title").Parse(""); err != nil {
			return err
		}
	}
	return nil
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
	return v.RenderTheme(w, r, "", name, data, flashes...)
}

// RenderTheme seleciona um tema para esta renderização. O nome vazio usa a base.
func (v *View) RenderTheme(w io.Writer, r *http.Request, theme, name string, data any, flashes ...Flash) (err error) {
	var ctx context.Context
	if r != nil { ctx = r.Context() }
	finish := telemetry.Begin(ctx, telemetry.ViewRender)
	defer func() { finish(telemetry.Result(err)) }()
	pages := v.pages
	if theme != "" {
		var ok bool
		pages, ok = v.themes[theme]
		if !ok {
			return fmt.Errorf("view: tema %q não encontrado", theme)
		}
	}
	page, ok := pages[name]
	if !ok {
		return fmt.Errorf("view: template %q não encontrado", name)
	}
	t, err := page.Clone()
	if err != nil {
		return err
	}
	t.Funcs(helpers(r))
	t.Funcs(template.FuncMap{"flash": func() (template.HTML, error) { return renderFlashElements(t, flashes) }})
	t.Funcs(template.FuncMap{"cell": func(name string) (any, error) {
		load, ok := v.cells[name]
		if !ok {
			return nil, fmt.Errorf("view: Cell %q não encontrada", name)
		}
		return load(r)
	}})
	return t.ExecuteTemplate(w, path.Base(layout), data)
}

// RenderElement executes an element from the compiled page and selected theme,
// with the same request helpers and Cells, but without wrapping it in a layout.
func (v *View) RenderElement(w io.Writer,r *http.Request,theme,pageName,element string,data any)(err error){
	var ctx context.Context
	if r!=nil{ctx=r.Context()}
	finish:=telemetry.Begin(ctx,telemetry.ViewRender)
	defer func(){finish(telemetry.Result(err))}()
	if !fs.ValidPath(element)||element=="."{return fmt.Errorf("view: elemento inválido")}
	pages:=v.pages
	if theme!=""{var ok bool;pages,ok=v.themes[theme];if !ok{return fmt.Errorf("view: tema %q não encontrado",theme)}}
	page,ok:=pages[pageName]
	if !ok{return fmt.Errorf("view: página %q não encontrada",pageName)}
	name:="element/"+element
	if page.Lookup(name)==nil{return fmt.Errorf("view: elemento %q não encontrado",element)}
	t,err:=page.Clone();if err!=nil{return err}
	t.Funcs(helpers(r))
	t.Funcs(template.FuncMap{"flash":func()(template.HTML,error){return renderFlashElements(t,nil)},"cell":func(name string)(any,error){load,ok:=v.cells[name];if !ok{return nil,fmt.Errorf("view: Cell %q não encontrada",name)};return load(r)}})
	return t.ExecuteTemplate(w,name,data)
}
