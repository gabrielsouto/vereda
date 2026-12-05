package view

import (
	"fmt"
	"html/template"
	"maps"
	"path"
	"slices"
	"text/template/parse"
)

// Validate confere as referências estáticas de cada layout e tema sem executar
// helpers ou exigir os dados que só existem durante uma requisição.
func (v *View) Validate() error {
	if err := validatePages(v.pages); err != nil {
		return err
	}
	for _, theme := range slices.Sorted(maps.Keys(v.themes)) {
		if err := validatePages(v.themes[theme]); err != nil {
			return fmt.Errorf("view: tema %q: %w", theme, err)
		}
	}
	return nil
}

func validatePages(pages map[string]*template.Template) error {
	for _, name := range slices.Sorted(maps.Keys(pages)) {
		page := pages[name]
		visited := make(map[string]bool)
		if err := validateTemplate(page, path.Base(layout), visited); err != nil {
			return fmt.Errorf("view: %s: %w", name, err)
		}
	}
	return nil
}

func validateTemplate(page *template.Template, name string, visited map[string]bool) error {
	if visited[name] {
		return nil
	}
	visited[name] = true
	target := page.Lookup(name)
	if target == nil || target.Tree == nil {
		return fmt.Errorf("template %q não definido", name)
	}
	return validateReferences(page, target.Tree.Root, visited)
}

func validateReferences(page *template.Template, list *parse.ListNode, visited map[string]bool) error {
	if list == nil {
		return nil
	}
	for _, node := range list.Nodes {
		var err error
		switch n := node.(type) {
		case *parse.TemplateNode:
			err = validateTemplate(page, n.Name, visited)
		case *parse.IfNode:
			err = validateBranches(page, n.BranchNode, visited)
		case *parse.RangeNode:
			err = validateBranches(page, n.BranchNode, visited)
		case *parse.WithNode:
			err = validateBranches(page, n.BranchNode, visited)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func validateBranches(page *template.Template, branch parse.BranchNode, visited map[string]bool) error {
	if err := validateReferences(page, branch.List, visited); err != nil {
		return err
	}
	return validateReferences(page, branch.ElseList, visited)
}
