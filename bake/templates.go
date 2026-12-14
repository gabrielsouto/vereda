package bake

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"strings"
	"text/template"
)

//go:embed templates
var embedded embed.FS

// Templates escolhe de onde vem cada template do gerador. Um arquivo com o
// mesmo nome em Local substitui o embutido; os demais continuam vindo do
// framework. É o papel de templates/plugin/Bake na aplicação CakePHP.
//
// Os nomes são relativos à pasta templates do pacote, como "entity.go.tmpl"
// ou "command/command.go.tmpl". Os templates usam os delimitadores [[ ]],
// para não colidir com os {{ }} dos templates HTML gerados.
type Templates struct {
	Local fs.FS
	// Theme has priority over local and embedded templates.
	Theme fs.FS
}

func (t Templates) source(name string) (fs.FS, string, error) {
	for _,source:=range []fs.FS{t.Theme,t.Local}{
		if source==nil{continue}
		if _,err:=fs.Stat(source,name);err==nil{return source,name,nil}else if !errors.Is(err,fs.ErrNotExist){return nil,"",fmt.Errorf("bake: template %s: %w",name,err)}
	}
	return embedded, "templates/" + name, nil
}

func (t Templates) render(name string, d any) ([]byte, error) {
	files, file, err := t.source(name)
	if err != nil {
		return nil, err
	}
	parsed, err := template.New(name[strings.LastIndex(name, "/")+1:]).Delims("[[", "]]").Funcs(template.FuncMap{
		"title": func(s string) string {
			words := strings.Fields(s)
			for i, w := range words {
				words[i] = strings.ToUpper(w[:1]) + w[1:]
			}
			return strings.Join(words, " ")
		},
		"words": strings.Fields,
	}).ParseFS(files, file)
	if err != nil {
		return nil, fmt.Errorf("bake: template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := parsed.Execute(&buf, d); err != nil {
		return nil, fmt.Errorf("bake: template %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// file renderiza um template e formata a saída quando ela é código Go.
func (t Templates) file(name, out string, d any) (File, error) {
	content, err := t.render(name, d)
	if err != nil {
		return File{}, err
	}
	if strings.HasSuffix(out, ".go") {
		formatted, err := format.Source(content)
		if err != nil {
			return File{}, fmt.Errorf("bake: %s: %w\n%s", out, err, content)
		}
		content = formatted
	}
	return File{Path: out, Content: content}, nil
}
