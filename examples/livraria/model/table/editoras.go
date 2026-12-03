package table

import (
	"context"

	"github.com/gabrielsouto/vereda/orm"
)

type EditorasTable struct{ DB orm.Queryer }

type ResumoEditora struct {
	ID          int64  `json:"id"`
	Nome        string `json:"nome"`
	TotalLivros int64  `json:"total_livros"`
}

// LivrosPorEditora mantém editoras com zero livros. O ano restringe o JOIN,
// preservando o lado das editoras, e COUNT ignora IDs nulos de livros.
func (t EditorasTable) LivrosPorEditora(ctx context.Context, ano string) ([]ResumoEditora, error) {
	id, nome, livro := orm.Col("editora.id"), orm.Col("editora.nome"), orm.Col("livro.id")
	on := orm.Eq(orm.Col("livro.editora_id"), id)
	if ano != "" {
		on = orm.And(on, orm.Eq(orm.Col("livro.ano_publicacao"), orm.Value(ano)))
	}
	return orm.Select(t.DB, "editora", func(row *ResumoEditora) []any {
		return []any{&row.ID, &row.Nome, &row.TotalLivros}
	}, id, nome, orm.Count(livro).As("total_livros")).
		LeftJoin("livro", on).
		GroupBy(id, nome).
		OrderBy(id, false).
		All(ctx)
}
