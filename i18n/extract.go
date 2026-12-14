package i18n

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

// ImportPath é o caminho do pacote; Extract só lê arquivos que o importam.
const ImportPath = "github.com/gabrielsouto/vereda/i18n"

// Extract lê o código Go sob os caminhos de fsys e reúne as mensagens
// traduzíveis por domínio, como "bin/cake i18n extract". Reconhece as
// chamadas Text(domínio, msgid, ...), Count(domínio, chave, n) e
// Plural(domínio, singular, plural, n) com textos literais, em arquivos que
// importam o pacote i18n. Arquivos _test.go, testdata e vendor ficam de fora.
// As referências usam caminho/arquivo.go:linha e cada domínio vira um .pot.
func Extract(fsys fs.FS, paths ...string) (map[string]*File, error) {
	return Extractor{}.Extract(fsys, paths...)
}

// Extractor configura a seleção de fontes e o diagnóstico das chamadas
// cujo domínio ou mensagem não pode ser determinado estaticamente.
type Extractor struct {
	Exclude     []string
	MarkerError func(file string, line int, method string)
}

// Extract aceita diretórios ou arquivos individuais no sistema fornecido.
func (e Extractor) Extract(fsys fs.FS, paths ...string) (map[string]*File, error) {
	if len(paths) == 0 {
		paths = []string{"."}
	}
	domains := map[string]*File{}
	seen := map[string]bool{}
	for _, root := range paths {
		err := fs.WalkDir(fsys, root, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if base := d.Name(); name != root && (base == "testdata" || base == "vendor" || strings.HasPrefix(base, ".") || slices.Contains(e.Exclude, base)) {
					return fs.SkipDir
				}
				return nil
			}
			if path.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") || seen[name] {
				return nil
			}
			seen[name] = true
			source, err := fs.ReadFile(fsys, name)
			if err != nil {
				return err
			}
			return e.extractFile(domains, name, source)
		})
		if err != nil {
			return nil, err
		}
	}
	for _, f := range domains {
		slices.SortFunc(f.Entries, func(a, b Entry) int {
			return cmp.Or(strings.Compare(a.Context, b.Context), strings.Compare(a.ID, b.ID))
		})
	}
	return domains, nil
}

func (e Extractor) extractFile(domains map[string]*File, name string, source []byte) error {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, name, source, parser.SkipObjectResolution)
	if err != nil {
		return fmt.Errorf("i18n: %w", err)
	}
	if !slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool { return spec.Path.Value == strconv.Quote(ImportPath) }) {
		return nil
	}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		var need int
		switch selector.Sel.Name {
		case "Text", "Count":
			need = 2
		case "Plural":
			need = 3
		default:
			return true
		}
		markerError := func() {
			if e.MarkerError != nil {
				e.MarkerError(name, files.Position(call.Pos()).Line, selector.Sel.Name)
			}
		}
		if len(call.Args) < need {
			markerError()
			return true
		}
		texts := make([]string, need)
		for i := range need {
			literal, ok := call.Args[i].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				markerError()
				return true
			}
			texts[i], _ = strconv.Unquote(literal.Value)
		}
		entry := Entry{ID: texts[1]}
		switch selector.Sel.Name {
		case "Count":
			entry.Plural = texts[1]
		case "Plural":
			entry.Plural = texts[2]
		}
		domain := texts[0]
		if domains[domain] == nil {
			domains[domain] = &File{Header: potHeader}
		}
		ref := fmt.Sprintf("%s:%d", name, files.Position(call.Pos()).Line)
		if existing, ok := domains[domain].Find("", entry.ID); ok {
			if !slices.Contains(existing.References, ref) {
				existing.References = append(existing.References, ref)
			}
			if existing.Plural == "" {
				existing.Plural = entry.Plural
			}
			return true
		}
		entry.References = []string{ref}
		domains[domain].Entries = append(domains[domain].Entries, entry)
		return true
	})
	return nil
}

const potHeader = "MIME-Version: 1.0\nContent-Type: text/plain; charset=UTF-8\nContent-Transfer-Encoding: 8bit\nPlural-Forms: nplurals=INTEGER; plural=EXPRESSION;\n"
