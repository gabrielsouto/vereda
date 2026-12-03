package i18n

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

// Entry é uma mensagem de um arquivo gettext (.po ou .pot).
type Entry struct {
	Context    string
	ID         string
	Plural     string
	Str        string
	StrPlural  []string
	References []string
}

// File é um catálogo gettext: cabeçalho e mensagens.
type File struct {
	Header  string
	Entries []Entry
}

// Find devolve a mensagem pelo contexto e identificador.
func (f *File) Find(context, id string) (*Entry, bool) {
	for i := range f.Entries {
		if f.Entries[i].Context == context && f.Entries[i].ID == id {
			return &f.Entries[i], true
		}
	}
	return nil, false
}

// WriteTo grava o catálogo no formato gettext, com as referências em
// comentários "#:" e as mensagens na ordem do arquivo.
func (f *File) WriteTo(w io.Writer) (int64, error) {
	var b strings.Builder
	b.WriteString("msgid \"\"\nmsgstr \"\"\n")
	for _, line := range strings.SplitAfter(f.Header, "\n") {
		if line != "" {
			b.WriteString(quote(line) + "\n")
		}
	}
	for _, e := range f.Entries {
		b.WriteString("\n")
		for _, ref := range e.References {
			b.WriteString("#: " + ref + "\n")
		}
		if e.Context != "" {
			b.WriteString("msgctxt " + quote(e.Context) + "\n")
		}
		b.WriteString("msgid " + quote(e.ID) + "\n")
		if e.Plural != "" {
			b.WriteString("msgid_plural " + quote(e.Plural) + "\n")
			forms := e.StrPlural
			if len(forms) == 0 {
				forms = []string{"", ""}
			}
			for i, s := range forms {
				fmt.Fprintf(&b, "msgstr[%d] %s\n", i, quote(s))
			}
			continue
		}
		b.WriteString("msgstr " + quote(e.Str) + "\n")
	}
	n, err := io.WriteString(w, b.String())
	return int64(n), err
}

// quote usa as aspas do Go, que mantêm UTF-8 imprimível como está e
// escapam quebras de linha, tabulações, aspas e barras como o gettext.
func quote(s string) string { return strconv.Quote(s) }

// ParsePO lê um arquivo .po ou .pot. Entradas obsoletas (#~) e comentários
// que não sejam referências são ignorados.
func ParsePO(r io.Reader) (*File, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	file := &File{}
	var current *Entry
	var target *string
	hasStr, headerDone := false, false
	flush := func() {
		if current == nil {
			return
		}
		if current.ID == "" && current.Context == "" && !headerDone {
			file.Header = current.Str
			headerDone = true
		} else {
			file.Entries = append(file.Entries, *current)
		}
		current, target, hasStr = nil, nil, false
	}
	start := func() {
		if current == nil {
			current = &Entry{}
		}
	}
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		switch {
		case text == "":
			flush()
		case strings.HasPrefix(text, "#:"):
			if hasStr {
				flush()
			}
			start()
			current.References = append(current.References, strings.Fields(text[2:])...)
		case strings.HasPrefix(text, "#"):
		case strings.HasPrefix(text, "\""):
			if target == nil {
				return nil, fmt.Errorf("i18n: linha %d: texto sem campo", line)
			}
			value, err := strconv.Unquote(text)
			if err != nil {
				return nil, fmt.Errorf("i18n: linha %d: %w", line, err)
			}
			*target += value
		default:
			keyword, rest, _ := strings.Cut(text, " ")
			value, err := strconv.Unquote(strings.TrimSpace(rest))
			if err != nil {
				return nil, fmt.Errorf("i18n: linha %d: %w", line, err)
			}
			if (keyword == "msgctxt" || keyword == "msgid") && hasStr {
				flush()
			}
			start()
			switch {
			case keyword == "msgctxt":
				current.Context, target = value, &current.Context
			case keyword == "msgid":
				current.ID, target = value, &current.ID
			case keyword == "msgid_plural":
				current.Plural, target = value, &current.Plural
			case keyword == "msgstr":
				current.Str, target, hasStr = value, &current.Str, true
			case strings.HasPrefix(keyword, "msgstr[") && strings.HasSuffix(keyword, "]"):
				index, err := strconv.Atoi(keyword[len("msgstr[") : len(keyword)-1])
				if err != nil || index != len(current.StrPlural) {
					return nil, fmt.Errorf("i18n: linha %d: índice de plural %s", line, keyword)
				}
				current.StrPlural = append(current.StrPlural, value)
				target, hasStr = &current.StrPlural[index], true
			default:
				return nil, fmt.Errorf("i18n: linha %d: campo %q desconhecido", line, keyword)
			}
		}
	}
	flush()
	return file, scanner.Err()
}

// pluralForms mapeia msgstr[i] para as formas do CLDR. Com duas formas, o
// caso comum do gettext ("nplurals=2; plural=(n != 1)"), são One e Other.
var pluralForms = map[int][]plural.Form{
	1: {plural.Other},
	2: {plural.One, plural.Other},
	3: {plural.One, plural.Few, plural.Other},
	4: {plural.One, plural.Few, plural.Many, plural.Other},
}

// AddFile acrescenta ao catálogo as traduções preenchidas de um .po, como o
// carregamento de resources/locales/<idioma>/<domínio>.po no CakePHP. A
// chave é o msgid; mensagens com contexto ficam em "contexto\x04msgid",
// a convenção do gettext.
func (c Catalog) AddFile(tag language.Tag, domain string, f *File) error {
	if c[tag] == nil {
		c[tag] = map[string]map[string]Message{}
	}
	if c[tag][domain] == nil {
		c[tag][domain] = map[string]Message{}
	}
	for _, e := range f.Entries {
		key := e.ID
		if e.Context != "" {
			key = e.Context + "\x04" + e.ID
		}
		if e.Plural == "" {
			if e.Str != "" {
				c[tag][domain][key] = Message{Text: e.Str}
			}
			continue
		}
		forms, ok := pluralForms[len(e.StrPlural)]
		if !ok {
			return fmt.Errorf("i18n: %s tem %d formas de plural", e.ID, len(e.StrPlural))
		}
		if slices.Contains(e.StrPlural, "") {
			continue
		}
		message := Message{Plurals: map[plural.Form]string{}}
		for i, form := range forms {
			message.Plurals[form] = e.StrPlural[i]
		}
		c[tag][domain][key] = message
	}
	return nil
}
