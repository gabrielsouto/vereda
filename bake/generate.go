package bake

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"
)

// Field é uma coluna com os nomes que o código gerado usa.
type Field struct {
	Column
	Go        string // Title
	GoType    string // string
	Label     string // Rótulo de formulário, sem o sufixo _id.
	FullLabel string // Rótulo de tabela, com o sufixo _id quando houver.
	Sample    string // Valor válido usado pelo teste gerado.
}

func (f Field) Nullable() bool { return !f.PrimaryKey && !f.NotNull }

// Temporal devolve o layout de data de uma coluna date, time, datetime ou
// timestamp, ou vazio para as demais.
func (f Field) Temporal() string {
	switch t := f.Type; {
	case strings.Contains(t, "datetime"), strings.Contains(t, "timestamp"):
		return "2006-01-02 15:04:05"
	case strings.Contains(t, "date"):
		return "2006-01-02"
	case strings.Contains(t, "time"):
		return "15:04:05"
	}
	return ""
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
	// Command aparece no cabeçalho dos arquivos gerados.
	Command string
	// TimestampCreate e TimestampUpdate são as colunas que o Timestamp da
	// Table preenche, como o TimestampBehavior que o bake do Cake liga.
	TimestampCreate, TimestampUpdate []string
	// Records são as linhas da fixture.
	Records [][]fixtureValue
}

func fields(cols []Column) []Field {
	out := make([]Field, len(cols))
	for i, c := range cols {
		goType := map[string]string{"int": "int64", "string": "string", "bool": "bool"}[c.Kind]
		sample := "1"
		if layout := (Field{Column: c}).Temporal(); layout != "" {
			sample = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).Format(layout)
		} else if goType == "string" {
			sample = "Valor gerado pelo bake"
			if c.MaxLength > 0 && c.MaxLength < len(sample) {
				sample = sample[:c.MaxLength]
			}
		}
		out[i] = Field{Column: c, Go: GoName(c.Name), GoType: goType,
			Label: localLabel(Humanize(c.Name)), FullLabel: localLabel(HumanizeFull(c.Name)), Sample: sample}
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
		// Como o bake do Cake, created, modified e updated ficam fora do
		// formulário e da validação: o Timestamp da Table os preenche.
		switch f.Name {
		case "created":
			d.TimestampCreate = append(d.TimestampCreate, f.Name)
			continue
		case "modified", "updated":
			d.TimestampCreate = append(d.TimestampCreate, f.Name)
			d.TimestampUpdate = append(d.TimestampUpdate, f.Name)
			continue
		}
		d.Editable = append(d.Editable, f)
		d.HasNullable = d.HasNullable || f.Nullable()
		if f.GoType == "int64" {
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

// Part é uma das saídas do bake all, que o Cake também gera em separado
// com bake model, bake controller, bake template, bake fixture e bake test.
type Part string

const (
	// Model gera a entidade e a Table (bake model).
	Model Part = "model"
	// Controller gera o controller e as rotas do fallbacks() (bake controller).
	Controller Part = "controller"
	// Template gera index, view, add e edit (bake template).
	Template Part = "template"
	// Fixture gera os registros de teste da tabela (bake fixture).
	Fixture Part = "fixture"
	// Test gera o teste do CRUD (bake test).
	Test Part = "test"
)

// Parts são as partes do bake all, na ordem em que o Cake as gera.
var Parts = []Part{Model, Controller, Template, Fixture, Test}

// Options ajusta uma geração.
type Options struct {
	// Command é o comando que aparece no cabeçalho dos arquivos; o padrão é
	// "bake all <tabela>".
	Command string
	// Records é o número de linhas da fixture, como o --count do Cake; o
	// padrão é 1.
	Records int
}

// Generate produz os arquivos de uma tabela com os templates embutidos.
func Generate(module string, t Table) ([]File, error) { return Templates{}.Generate(module, t) }

// Generate produz os arquivos de uma tabela, como o bake all do Cake:
// entidade, Table, controller, rotas, templates index, view, add e edit,
// fixture e teste. module é o caminho do módulo da aplicação
// (github.com/gabrielsouto/vereda/examples/cms).
func (templates Templates) Generate(module string, t Table) ([]File, error) {
	return templates.Bake(module, t, Options{}, Parts...)
}

// Bake produz só as partes pedidas de uma tabela.
func (templates Templates) Bake(module string, t Table, options Options, parts ...Part) ([]File, error) {
	if !hasID(t.Columns) {
		return nil, fmt.Errorf("bake: %s precisa de uma chave primária inteira id na primeira coluna", t.Name)
	}
	d, err := newData(module, t)
	if err != nil {
		return nil, err
	}
	d.Command = options.Command
	if d.Command == "" {
		d.Command = "bake all " + t.Name
	}
	count := options.Records
	if count <= 0 {
		count = 1
	}
	d.Records = fixtureRecords(d.Fields, count, time.Now())
	single := Singular(t.Name)
	var files []File
	add := func(tmpl, out string, d data) error {
		file, err := templates.file(tmpl, out, d)
		if err != nil {
			return err
		}
		files = append(files, file)
		return nil
	}
	type step struct{ tmpl, out string }
	steps := map[Part][]step{
		Model: {
			{"entity.go.tmpl", path.Join("model/entity", single+".go")},
			{"table.go.tmpl", path.Join("model/table", t.Name+".go")},
		},
		Controller: {
			{"controller.go.tmpl", path.Join("controller", t.Name+".go")},
			{"routes.go.tmpl", "routes_" + t.Name + ".go"},
		},
		Template: {
			{"index.html.tmpl", path.Join("templates", d.Plural, "index.html")},
			{"view.html.tmpl", path.Join("templates", d.Plural, "view.html")},
		},
		Fixture: {{"fixture.go.tmpl", path.Join("fixture", t.Name+".go")}},
		Test:    {{"test.go.tmpl", t.Name + "_baked_test.go"}},
	}
	for _, part := range parts {
		list, ok := steps[part]
		if !ok {
			return nil, fmt.Errorf("bake: parte desconhecida %q", part)
		}
		for _, s := range list {
			if err := add(s.tmpl, s.out, d); err != nil {
				return nil, err
			}
		}
		if part != Template {
			continue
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
	}
	return files, nil
}

// fixtureValue é uma coluna da fixture com o valor já escrito em Go.
type fixtureValue struct{ Name, Value string }

// loremText é o texto que o FixtureCommand do Cake usa em colunas text.
const loremText = "Lorem ipsum dolor sit amet, aliquet feugiat. Convallis morbi fringilla gravida," +
	" phasellus feugiat dapibus velit nunc, pulvinar eget sollicitudin venenatis cum nullam," +
	" vivamus ut a sed, mollitia lectus. Nulla vestibulum massa neque ut et, id hendrerit sit," +
	" feugiat in taciti enim proin nibh, tempor dignissim, rhoncus duis vestibulum nunc mattis convallis."

// fixtureRecords segue o _generateRecords do Cake: inteiros i+1, booleanos
// verdadeiros, strings "Lorem ipsum dolor sit amet" cortadas ao tamanho
// menos 2 e o parágrafo longo em colunas sem tamanho.
func fixtureRecords(fields []Field, count int, now time.Time) [][]fixtureValue {
	records := make([][]fixtureValue, count)
	for i := range records {
		for _, f := range fields {
			var value string
			switch {
			case f.GoType == "int64":
				value = strconv.Itoa(i + 1)
			case f.GoType == "bool":
				value = "true"
			case f.Temporal() != "":
				// Como o Cake, a data do momento em que a fixture foi gerada.
				value = strconv.Quote(now.Format(f.Temporal()))
			default:
				text := "Lorem ipsum dolor sit amet"
				switch {
				case f.MaxLength > 2:
					text = text[:min(len(text), f.MaxLength-2)]
				case f.MaxLength > 0:
					text = text[:f.MaxLength]
				default:
					text = loremText
				}
				value = strconv.Quote(text)
			}
			records[i] = append(records[i], fixtureValue{f.Name, value})
		}
	}
	return records
}
