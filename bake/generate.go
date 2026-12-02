package bake

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"path"
	"strconv"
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

func (f Field) Nullable() bool { return !f.PrimaryKey && !f.NotNull }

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

type relatedView struct {
	Target, Field, Label string
	TargetFields         []Field
	One                  bool
}

type direct struct {
	relatedView
	ForeignKey, Entity, JSON string
	Owner                    Field
}

type parent struct {
	Field, Entity, JSON, Target, SQLAlias string
	Key, Label                            Field
	Projection                            []Field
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
	Many                                      []Many
	Direct                                    []direct
	Related                                   []relatedView
	Parents                                   []parent
	ParentByColumn                            map[string]*parent
	Load                                      []string
	Required                                  *Field // primeira coluna obrigatória, para o teste de erro
	NeedsStrconv                              bool
	HasStringRule                             bool
	HasNullable                               bool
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

func newData(module string, t Table) (data, error) {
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
		d.HasNullable = d.HasNullable || f.Nullable()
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
	}
	used := map[string]bool{
		"Table": true, "DB": true, "Find": true, "Get": true, "NewEntity": true,
		"PatchEntity": true, "Save": true, "SaveChanges": true, "Delete": true,
		"InsertID": true, "UpdateByID": true, "DeleteByID": true, "ExistsBy": true,
	}
	for _, f := range d.Fields {
		used[f.Go] = true
	}
	for _, m := range t.BelongsToMany {
		target := Table{Name: m.Target, Columns: m.TargetColumns}
		many := Many{
			BelongsToMany: m, Field: Camelize(m.Target), Entity: Camelize(Singular(m.Target)),
			JSON: m.Target, Label: localLabel(Humanize(m.Target)),
			DisplayField: target.DisplayField(), TargetFields: fields(m.TargetColumns),
		}
		d.Many = append(d.Many, many)
		d.Related = append(d.Related, relatedView{Target: many.Target, Field: many.Field, Label: many.Label, TargetFields: many.TargetFields})
		used[many.Field] = true
		d.NeedsStrconv = true
	}
	// Uma tabela com duas FKs para a mesma origem precisa de dois aliases.
	targets := map[string]int{}
	for _, relations := range [][]HasRelation{t.HasOne, t.HasMany} {
		for _, r := range relations {
			targets[r.Target]++
		}
	}
	for i, relations := range [][]HasRelation{t.HasOne, t.HasMany} {
		for _, r := range relations {
			one := i == 0
			alias := r.Target
			if one {
				alias = Singular(alias)
			}
			if used[GoName(alias)] || strings.EqualFold(r.Target, t.Name) || targets[r.Target] > 1 {
				alias += "_por_" + r.ForeignKey
			}
			name := reserveAssociationName(used, alias)
			related := relatedView{Target: r.Target, Field: GoName(name), Label: localLabel(HumanizeFull(name)),
				TargetFields: fields(r.TargetColumns), One: one}
			var owner Field
			for _, f := range related.TargetFields {
				if f.Name == r.ForeignKey {
					owner = f
					break
				}
			}
			if owner.GoType != "int64" || !hasID(r.TargetColumns) {
				return data{}, fmt.Errorf("bake: associação %s.%s precisa de FK inteira e chave primária id", r.Target, r.ForeignKey)
			}
			d.Direct = append(d.Direct, direct{relatedView: related, ForeignKey: r.ForeignKey,
				Entity: Camelize(Singular(r.Target)), JSON: name, Owner: owner})
			d.Related = append(d.Related, related)
		}
	}
	d.ParentByColumn = make(map[string]*parent)
	for _, r := range t.BelongsTo {
		columns := t.BelongsToColumns[r]
		if len(columns) == 0 {
			continue
		}
		var key Field
		for _, f := range d.Fields {
			if f.Name == r.Column {
				key = f
				break
			}
		}
		if key.GoType != "int64" || !hasID(columns) {
			return data{}, fmt.Errorf("bake: relação %s.%s precisa de FK inteira e chave primária id", t.Name, r.Column)
		}
		alias := strings.TrimSuffix(r.Column, "_id")
		if alias == r.Column {
			alias = Singular(r.Target)
		}
		if used[GoName(alias)] {
			alias += "_por_" + r.Column
		}
		name := reserveAssociationName(used, alias)
		target := Table{Columns: columns}
		targetFields := fields(columns)
		display := targetFields[0]
		projection := []Field{display}
		for _, f := range targetFields[1:] {
			if f.Name == target.DisplayField() {
				display = f
				projection = append(projection, f)
				break
			}
		}
		sqlAlias := "bake_" + name
		if strings.EqualFold(sqlAlias, t.Name) {
			sqlAlias += "_parent"
		}
		p := parent{Field: GoName(name), Entity: Camelize(Singular(r.Target)), JSON: name, Target: r.Target,
			SQLAlias: sqlAlias, Key: key, Label: display, Projection: projection}
		d.Parents = append(d.Parents, p)
		d.ParentByColumn[key.Name] = &p
		d.Load = append(d.Load, p.Field)
	}
	for _, r := range d.Related {
		d.Load = append(d.Load, r.Field)
	}
	return d, nil
}

func reserveAssociationName(used map[string]bool, alias string) string {
	name := alias
	for suffix := 2; used[GoName(name)]; suffix++ {
		name = alias + "_" + strconv.Itoa(suffix)
	}
	used[GoName(name)] = true
	return name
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
	if !hasID(t.Columns) {
		return nil, fmt.Errorf("bake: %s precisa de uma chave primária inteira id na primeira coluna", t.Name)
	}
	d, err := newData(module, t)
	if err != nil {
		return nil, err
	}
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
