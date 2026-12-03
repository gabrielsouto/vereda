package table

import (
	"context"
	"math"

	"github.com/gabrielsouto/vereda/orm"
)

type EditorasTable struct{ DB orm.Queryer }

type ResumoEditora struct {
	ID          int64  `json:"id"`
	Nome        string `json:"nome"`
	TotalLivros int64  `json:"total_livros"`
}

type FiltroPrecos struct {
	Editoras []int64
	Titulo   string
	Padrao   string
	Teto     *int64
}

type PrecosEditora struct {
	ID    int64    `json:"id"`
	Total *float64 `json:"total"`
	Media *float64 `json:"media"`
	Menor *float64 `json:"menor"`
	Maior *float64 `json:"maior"`
}

// PrecosPorEditora aplica os filtros de livro no LEFT JOIN, preservando a
// editora quando nenhum livro corresponde. Nessa situação os preços são nulos.
func (t EditorasTable) PrecosPorEditora(ctx context.Context, filtro FiltroPrecos) ([]PrecosEditora, error) {
	id, titulo := orm.Col("editora.id"), orm.Col("livro.titulo")
	preco := orm.CastDecimal(orm.Col("livro.preco"), 18, 2)
	on := orm.Eq(orm.Col("livro.editora_id"), id)
	var titulos []orm.Predicate
	if filtro.Titulo != "" {
		titulos = append(titulos, orm.Eq(titulo, orm.Value(filtro.Titulo)))
	}
	if filtro.Padrao != "" {
		titulos = append(titulos, orm.Like(titulo, orm.Value(filtro.Padrao)))
	}
	if len(titulos) > 0 {
		on = orm.And(on, orm.Or(titulos...))
	}
	media := orm.Avg(preco)
	// A demonstração usa números JSON e apresenta as estatísticas com duas casas.
	q := orm.Select(t.DB, "editora", func(row *PrecosEditora) []any {
		return []any{&row.ID, &row.Total, &row.Media, &row.Menor, &row.Maior}
	}, id, orm.Sum(preco), media, orm.Min(preco), orm.Max(preco)).LeftJoin("livro", on).GroupBy(id).OrderBy(id, false)
	if filtro.Editoras != nil {
		q = q.Where(orm.In(id, orm.Values(filtro.Editoras...)...))
	}
	if filtro.Teto != nil {
		q = q.Having(orm.Or(orm.IsNull(media), orm.Not(orm.Gt(media, orm.Value(*filtro.Teto)))))
	}
	rows, err := q.All(ctx)
	for i := range rows {
		for _, value := range []*float64{rows[i].Total, rows[i].Media} {
			if value != nil {
				*value = math.Round(*value*100) / 100
			}
		}
	}
	return rows, err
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
