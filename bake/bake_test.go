package bake

import (
	"strings"
	"testing"
)

func TestInflexoes(t *testing.T) {
	for in, want := range map[string]string{"tags": "tag", "categories": "category", "boxes": "box", "users": "user", "address": "address"} {
		if got := Singular(in); got != want {
			t.Errorf("Singular(%q) = %q, esperava %q", in, got, want)
		}
	}
	if GoName("user_id") != "UserID" || Camelize("blog_posts") != "BlogPosts" || Humanize("user_id") != "User" || HumanizeFull("user_id") != "User Id" {
		t.Fatal("inflexão inesperada")
	}
}

// Generate a partir de um esquema montado à mão, sem banco.
func TestGenerate(t *testing.T) {
	schema := Table{
		Name: "tags",
		Columns: []Column{
			{Name: "id", Kind: "int", NotNull: true, PrimaryKey: true},
			{Name: "title", Kind: "string", NotNull: true, MaxLength: 191, Unique: true},
		},
		BelongsToMany: []BelongsToMany{{
			Target: "articles", Through: "articles_tags", ForeignKey: "tag_id", TargetForeignKey: "article_id",
			TargetColumns: []Column{{Name: "id", Kind: "int", PrimaryKey: true}, {Name: "title", Kind: "string"}},
		}},
	}
	files, err := Generate("example.org/app", schema)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = string(f.Content)
	}
	checks := map[string][]string{
		"model/entity/tag.go": {"type Tag struct", "Articles []Article `json:\"articles,omitzero\"`", "ArticlesIDs validation.IDs", "`json:\"articles[_ids]\"`"},
		"model/table/tags.go": {"func NewTags(", "validation.FieldRules[string]", "orm.SaveGraph(",
			`"Informe até 191 caracteres"`, `t.Unique("title", e.Title, nil, "unique", "Já existe um registro com este valor")`},
		"controller/tags.go":        {"type TagsController struct", `orm.List(ctx, c.Tags.DB, "articles", "title", "id")`},
		"routes_tags.go":            {`mux.Handle("POST /tags/delete/{id}", protect(`},
		"tags_baked_test.go":        {"func TestTagsBaked("},
		"templates/Tags/index.html": {`{{$p.Sort "title" "Título"}}`, `{{postLink "Excluir"`},
		"templates/Tags/edit.html":  {`{{.MultiSelect "articles._ids" "Artigos" $.Data.Articles}}`, `action="/tags/edit/{{$.Data.Tag.ID}}"`},
	}
	for path, wants := range checks {
		content, ok := byPath[path]
		if !ok {
			t.Fatalf("faltou %s", path)
		}
		for _, w := range wants {
			if !strings.Contains(content, w) {
				t.Errorf("%s sem %q", path, w)
			}
		}
	}
	if _, err := Generate("example.org/app", Table{Name: "x", Columns: []Column{{Name: "code"}}}); err == nil {
		t.Fatal("tabela sem id deveria falhar")
	}
}
