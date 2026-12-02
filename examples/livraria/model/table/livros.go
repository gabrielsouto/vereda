package table

import (
	"github.com/gabrielsouto/vereda/examples/livraria/model/entity"
	"github.com/gabrielsouto/vereda/orm"
)

type LivrosTable struct {
	orm.Table[entity.Livro]
	Editoras orm.BelongsTo[entity.Livro]
	Autores  orm.BelongsToMany[entity.Livro, entity.Autor]
}

func NewLivros(db orm.Queryer, dialect orm.Dialect) LivrosTable {
	return LivrosTable{
		Table: orm.Table[entity.Livro]{
			DB: db, Dialect: dialect,
			Projection: orm.Projection[entity.Livro]{
				Name: "livro", Columns: []string{"id", "titulo", "editora_id"},
				Targets: func(l *entity.Livro) []any { return []any{&l.ID, &l.Titulo, &l.EditoraID} },
			},
		},
		Editoras: orm.BelongsTo[entity.Livro]{
			ForeignKey: "editora_id",
			Projection: orm.Projection[entity.Livro]{
				Name: "editora", Columns: []string{"id", "nome"},
				Targets: func(l *entity.Livro) []any { return []any{&l.Editora.ID, &l.Editora.Nome} },
			},
		},
		Autores: orm.BelongsToMany[entity.Livro, entity.Autor]{
			Through: "autor_livro", ForeignKey: "livro_id", TargetForeignKey: "autor_id",
			Target: orm.Projection[entity.Autor]{
				Name: "autor", Columns: []string{"id", "nome"},
				Targets: func(a *entity.Autor) []any { return []any{&a.ID, &a.Nome} },
			},
			Sort: "id",
			ID:   func(l *entity.Livro) int64 { return l.ID },
			Set:  func(l *entity.Livro, autores []entity.Autor) { l.Autores = autores },
		},
	}
}
