package view

import (
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gabrielsouto/vereda/i18n"
	"github.com/gabrielsouto/vereda/orm"
)

// helperStubs registra os nomes dos helpers na leitura dos templates.
// A versão ligada à requisição entra em Render.
var helperStubs = template.FuncMap{
	"paginator":    func(orm.Paging) Paginator { return Paginator{} },
	"form":         formHelper,
	"flash":        func() template.HTML { return "" },
	"postLink":     postLink,
	"csrfField":    func() template.HTML { return "" },
	"formToken":    func() template.HTML { return "" },
	"formTokenFor": func(string) template.HTML { return "" },
	"identity":     func() string { return "" },
	"locale":       func() string { return "en-US" },
	"translate":    func(_, key string, _ ...any) string { return key },
}

// helpers liga os helpers à requisição e às mensagens Flash desta resposta.
func helpers(r *http.Request) template.FuncMap {
	token := CSRFToken(r.Context())
	formToken, _ := r.Context().Value(formTokenKey{}).(string)
	namedTokens, _ := r.Context().Value(namedFormTokensKey{}).(map[string]string)
	settings, localized := i18n.FromContext(r.Context())
	filters := r.URL.Query()
	for _, key := range []string{"page", "limit", "sort", "direction"} {
		filters.Del(key)
	}
	return template.FuncMap{
		"paginator": func(p orm.Paging) Paginator {
			return Paginator{paging: p, path: r.URL.Path, filters: filters.Encode()}
		},
		"form": formHelper,
		"postLink": func(title, url, confirm string) template.HTML {
			return postLinkWithToken(title, url, confirm, token)
		},
		"csrfField":    func() template.HTML { return hiddenToken("_csrfToken", token) },
		"formToken":    func() template.HTML { return hiddenToken("_formToken", formToken) },
		"formTokenFor": func(name string) template.HTML { return hiddenToken("_formToken", namedTokens[name]) },
		// No layout, {{identity}} é o e-mail do usuário logado ou vazio.
		"identity": func() string { return identityFrom(r.Context()) },
		"locale": func() string {
			if !localized {
				return "en-US"
			}
			return settings.Translator.Locale.String()
		},
		"translate": settings.Translator.Text,
		// __ é o __() do Cake: traduz no domínio default e troca {0}, {1}...
		"__": func(key string, args ...any) string {
			if localized {
				key = settings.Translator.Text("default", key)
			}
			return placeholders(key, args)
		},
	}
}

// Paginator gera os links de página com a mesma marcação do PaginatorHelper do
// CakePHP 5 nas opções padrão. No template: {{with paginator .Paging}}...{{end}}.
type Paginator struct {
	paging  orm.Paging
	path    string
	filters string
}

// url segue generateUrl(): omite page=1, repete limit quando ele difere do
// padrão e mantém a ordenação atual. A ordem dos parâmetros é a do Cake.
func (p Paginator) url(page int) string {
	var parts []string
	if page != 1 {
		parts = append(parts, "page="+strconv.Itoa(page))
	}
	if p.paging.Limit != 0 {
		parts = append(parts, "limit="+strconv.Itoa(p.paging.Limit))
	}
	if p.paging.Sort != "" {
		parts = append(parts, "sort="+url.QueryEscape(p.paging.Sort), "direction="+p.paging.Direction)
	}
	return p.join(parts)
}

func (p Paginator) join(parts []string) string {
	if p.filters != "" {
		parts = append(parts, p.filters)
	}
	if len(parts) == 0 {
		return p.path
	}
	return p.path + "?" + strings.Join(parts, "&")
}

// Sort equivale a $this->Paginator->sort($field): o link de cabeçalho de coluna.
// Na coluna já ordenada, o link inverte a direção e ganha a classe asc ou desc.
func (p Paginator) Sort(field, label string) template.HTML {
	dir, class := "asc", ""
	if p.paging.Sort == field {
		if p.paging.Direction == "asc" {
			dir, class = "desc", ` class="asc"`
		} else {
			class = ` class="desc"`
		}
	}
	parts := []string{"sort=" + url.QueryEscape(field), "direction=" + dir}
	if p.paging.Limit != 0 {
		parts = append(parts, "limit="+strconv.Itoa(p.paging.Limit))
	}
	return template.HTML(`<a` + class + ` href="` + esc(p.join(parts)) + `">` + esc(label) + `</a>`)
}

// First equivale a $this->Paginator->first($title): some na primeira página.
func (p Paginator) First(title string) template.HTML {
	if p.paging.PageCount <= 1 || p.paging.CurrentPage <= 1 {
		return ""
	}
	return template.HTML(`<li class="first"><a href="` + esc(p.url(1)) + `">` + esc(title) + `</a></li>`)
}

// Last equivale a $this->Paginator->last($title): some na última página.
func (p Paginator) Last(title string) template.HTML {
	if p.paging.PageCount <= 1 || p.paging.CurrentPage >= p.paging.PageCount {
		return ""
	}
	return template.HTML(`<li class="last"><a href="` + esc(p.url(p.paging.PageCount)) + `">` + esc(title) + `</a></li>`)
}

func esc(s string) string { return template.HTMLEscapeString(s) }

// Prev equivale a $this->Paginator->prev($title).
func (p Paginator) Prev(title string) template.HTML {
	if !p.paging.HasPrevPage {
		return template.HTML(`<li class="prev disabled"><a>` + esc(title) + `</a></li>`)
	}
	return template.HTML(`<li class="prev"><a rel="prev" href="` + esc(p.url(p.paging.CurrentPage-1)) + `">` + esc(title) + `</a></li>`)
}

// Next equivale a $this->Paginator->next($title).
func (p Paginator) Next(title string) template.HTML {
	if !p.paging.HasNextPage {
		return template.HTML(`<li class="next disabled"><a>` + esc(title) + `</a></li>`)
	}
	return template.HTML(`<li class="next"><a rel="next" href="` + esc(p.url(p.paging.CurrentPage+1)) + `">` + esc(title) + `</a></li>`)
}

// Numbers equivale a $this->Paginator->numbers() com modulus 8 e sem first/last.
func (p Paginator) Numbers() template.HTML {
	const modulus = 8
	pages, current := p.paging.PageCount, p.paging.CurrentPage
	if pages <= 1 {
		return ""
	}
	start, end := 1, pages
	if pages > modulus {
		// _getNumbersStartAndEnd() do Cake.
		half := modulus / 2
		end = min(pages, max(1+modulus, current+half))
		start = max(1, min(pages-modulus, current-half-modulus%2))
	}
	var b strings.Builder
	for i := start; i <= end; i++ {
		if i == current {
			b.WriteString(`<li class="active"><a href="">` + strconv.Itoa(i) + `</a></li>`)
			continue
		}
		b.WriteString(`<li><a href="` + esc(p.url(i)) + `">` + strconv.Itoa(i) + `</a></li>`)
	}
	return template.HTML(b.String())
}

// Counter equivale a $this->Paginator->counter($format) com os marcadores
// {{page}}, {{pages}}, {{current}}, {{count}}, {{start}} e {{end}}.
func (p Paginator) Counter(format string) string {
	pg := p.paging
	return strings.NewReplacer(
		"{{page}}", strconv.Itoa(pg.CurrentPage),
		"{{pages}}", strconv.Itoa(max(pg.PageCount, 1)),
		"{{current}}", strconv.Itoa(pg.Count),
		"{{count}}", strconv.Itoa(pg.TotalCount),
		"{{start}}", strconv.Itoa(pg.Start),
		"{{end}}", strconv.Itoa(pg.End),
	).Replace(format)
}
