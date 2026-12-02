package bake

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"path"
	"strings"
	"text/template"
)

//go:embed templates/*.tmpl
var templates embed.FS

// Field é uma coluna com os nomes que o código gerado usa.
type Field struct {
	Column
	Go        string // Title
	GoType    string // string
	Label     string // Rótulo de formulário, sem o sufixo _id.
	FullLabel string // Rótulo de tabela, com o sufixo _id quando houver.
}

// Many é uma associação belongsToMany com os nomes do código gerado.
type Many struct {
	BelongsToMany
	Field        string // Articles
	Entity       string // Article
	JSON         string // articles
	Label        string // Artigos
	DisplayField string // title
	TargetFields []Field
}

// localLabel traduz os termos comuns do scaffolding. Nomes próprios do
// domínio continuam vindo do esquema e podem ser editados no template gerado.
func localLabel(name string) string {
	switch name {
	case "Id":
		return "ID"
	case "Title":
		return "Título"
	case "Name":
		return "Nome"
	case "User":
		return "Usuário"
	case "User Id":
		return "ID do usuário"
	case "Articles":
		return "Artigos"
	default:
		return name
	}
}

type data struct {
	Module, Table, Entity, Plural, Var, Human string
	Fields, Editable                          []Field
	ViewFields                                []Field // textos, depois números e booleanos, como no view do Bake
	Display                                   Field
	LookupField                               *Field
	Many                                      []Many
	Required                                  *Field // primeira coluna obrigatória, para o teste de erro
	NeedsStrconv                              bool
	HasStringRule                             bool
	// Usados pelo template de formulário.
	Action, FormAction string
}

func fields(cols []Column) []Field {
	out := make([]Field, len(cols))
	for i, c := range cols {
		goType := map[string]string{"int": "int64", "string": "string", "bool": "bool"}[c.Kind]
		out[i] = Field{Column: c, Go: GoName(c.Name), GoType: goType,
			Label: localLabel(Humanize(c.Name)), FullLabel: localLabel(HumanizeFull(c.Name))}
	}
	return out
}

func newData(module string, t Table) data {
	d := data{
		Module: module, Table: t.Name, Entity: Camelize(Singular(t.Name)), Plural: Camelize(t.Name),
		Human: strings.ReplaceAll(Singular(t.Name), "_", " "),
	}
	d.Var = strings.ToLower(d.Entity[:1]) + d.Entity[1:]
	d.Fields = fields(t.Columns)
	for _, kind := range []string{"string", "int64", "bool"} {
		for _, f := range d.Fields {
			if f.GoType == kind {
				d.ViewFields = append(d.ViewFields, f)
			}
		}
	}
	for _, f := range d.Fields {
		if f.Name == t.DisplayField() {
			d.Display = f
		}
		if f.PrimaryKey {
			continue
		}
		d.Editable = append(d.Editable, f)
		if f.GoType != "string" {
			d.NeedsStrconv = true
		}
		if f.GoType == "string" && f.MaxLength > 0 {
			d.HasStringRule = true
		}
		if f.NotNull && d.Required == nil {
			rf := f
			d.Required = &rf
		}
		if f.Unique && f.NotNull && d.LookupField == nil {
			lf := f
			d.LookupField = &lf
		}
	}
	for _, m := range t.BelongsToMany {
		target := Table{Name: m.Target, Columns: m.TargetColumns}
		d.Many = append(d.Many, Many{
			BelongsToMany: m, Field: Camelize(m.Target), Entity: Camelize(Singular(m.Target)),
			JSON: m.Target, Label: localLabel(Humanize(m.Target)),
			DisplayField: target.DisplayField(), TargetFields: fields(m.TargetColumns),
		})
		d.NeedsStrconv = true
	}
	return d
}

// File é um arquivo gerado, com o caminho relativo à raiz da aplicação.
type File struct {
	Path    string
	Content []byte
}

// Generate produz os arquivos de uma tabela, como o bake all do Cake:
// entidade, Table, controller, rotas e os templates index, view, add e edit.
// module é o caminho do módulo da aplicação (github.com/gabrielsouto/vereda/examples/cms).
func Generate(module string, t Table) ([]File, error) {
	if len(t.Columns) == 0 || t.Columns[0].Name != "id" || !t.Columns[0].PrimaryKey {
		return nil, fmt.Errorf("bake: %s precisa de uma chave primária id na primeira coluna", t.Name)
	}
	d := newData(module, t)
	single := Singular(t.Name)
	var files []File
	add := func(tmpl, out string, d data) error {
		content, err := render(tmpl, d)
		if err != nil {
			return err
		}
		if strings.HasSuffix(out, ".go") {
			formatted, err := format.Source(content)
			if err != nil {
				return fmt.Errorf("bake: %s: %w\n%s", out, err, content)
			}
			content = formatted
		}
		files = append(files, File{Path: out, Content: content})
		return nil
	}
	steps := []struct{ tmpl, out string }{
		{"entity.go.tmpl", path.Join("model/entity", single+".go")},
		{"table.go.tmpl", path.Join("model/table", t.Name+".go")},
		{"controller.go.tmpl", path.Join("controller", t.Name+".go")},
		{"routes.go.tmpl", "routes_" + t.Name + ".go"},
		{"test.go.tmpl", t.Name + "_baked_test.go"},
		{"index.html.tmpl", path.Join("templates", d.Plural, "index.html")},
		{"view.html.tmpl", path.Join("templates", d.Plural, "view.html")},
	}
	for _, s := range steps {
		if err := add(s.tmpl, s.out, d); err != nil {
			return nil, err
		}
	}
	addForm, editForm := d, d
	addForm.Action, addForm.FormAction = "Adicionar", "/"+t.Name+"/add"
	editForm.Action, editForm.FormAction = "Editar", "/"+t.Name+"/edit/{{$.Data."+d.Entity+".ID}}"
	if err := add("form.html.tmpl", path.Join("templates", d.Plural, "add.html"), addForm); err != nil {
		return nil, err
	}
	if err := add("form.html.tmpl", path.Join("templates", d.Plural, "edit.html"), editForm); err != nil {
		return nil, err
	}
	return files, nil
}

func render(name string, d data) ([]byte, error) {
	t, err := template.New(name).Delims("[[", "]]").Funcs(template.FuncMap{
		"title": func(s string) string {
			words := strings.Fields(s)
			for i, w := range words {
				words[i] = strings.ToUpper(w[:1]) + w[1:]
			}
			return strings.Join(words, " ")
		},
	}).ParseFS(templates, "templates/"+name)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
