package view

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"example.org/vereda/orm"
)

// helperStubs registra os nomes dos helpers na leitura dos templates.
// A versão ligada à requisição entra em Render.
var helperStubs = template.FuncMap{
	"paginator": func(orm.Paging) Paginator { return Paginator{} },
	"form":      formHelper,
	"flash":     func() template.HTML { return "" },
}

// helpers liga os helpers à requisição e às mensagens Flash desta resposta.
func helpers(r *http.Request, flashes []Flash) template.FuncMap {
	return template.FuncMap{
		"paginator": func(p orm.Paging) Paginator { return Paginator{paging: p, path: r.URL.Path} },
		"form":      formHelper,
		// No layout, {{flash}} equivale a $this->Flash->render().
		"flash": func() template.HTML { return renderFlashes(flashes) },
	}
}

// Paginator gera os links de página com a mesma marcação do PaginatorHelper do
// CakePHP 5 nas opções padrão. No template: {{with paginator .Paging}}...{{end}}.
type Paginator struct {
	paging orm.Paging
	path   string
}

// url segue generateUrl(): omite page=1 e repete limit quando ele difere do padrão.
func (p Paginator) url(page int) string {
	parts := []string{}
	if page != 1 {
		parts = append(parts, "page="+strconv.Itoa(page))
	}
	if p.paging.Limit != 0 {
		parts = append(parts, "limit="+strconv.Itoa(p.paging.Limit))
	}
	if len(parts) == 0 {
		return p.path
	}
	return p.path + "?" + strings.Join(parts, "&")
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
