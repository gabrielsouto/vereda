package view

// Link contém o texto e a URL de um link. O template vereda/link aplica
// o escape de html/template ao texto e ao atributo href.
type Link struct {
	Text string
	URL  string
}

// Breadcrumbs é uma trilha de navegação ordenada. O último item representa
// a página atual e aparece como texto com aria-current.
type Breadcrumbs struct {
	Label string
	Items []Link
}

const navigationTemplates = `
{{define "vereda/link"}}<a href="{{.URL}}">{{.Text}}</a>{{end}}
{{define "vereda/stylesheet"}}<link rel="stylesheet" href="{{.}}">{{end}}
{{define "vereda/breadcrumbs"}}{{if .Items}}<nav aria-label="{{.Label}}"><ol>
{{$last := len (slice .Items 1)}}{{range $i, $item := .Items}}{{if eq $i $last}}
<li aria-current="page">{{$item.Text}}</li>{{else}}
<li>{{template "vereda/link" $item}}</li>{{end}}{{end}}
</ol></nav>{{end}}{{end}}
`
