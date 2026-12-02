package cadastro

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/gabrielsouto/vereda/orm"
)

type Registro map[string]any

type Pagina struct {
	Registros []Registro `json:"registros"`
	Paging    orm.Paging `json:"paging"`
}

type Cadastro struct {
	db      orm.Queryer
	dialeto orm.Dialect
}

func (c Cadastro) tabela(r *Recurso) orm.Table[Registro] {
	colunas := []string{"id"}
	for _, campo := range r.Campos {
		colunas = append(colunas, campo.Nome)
	}
	return orm.Table[Registro]{
		DB: c.db, Dialect: c.dialeto,
		Projection: orm.Projection[Registro]{
			Name: r.Tabela, Columns: colunas,
			Targets: func(registro *Registro) []any {
				*registro = make(Registro, len(colunas))
				destinos := make([]any, 0, len(colunas))
				destinos = append(destinos, scanner{*registro, "id", "id"})
				for _, campo := range r.Campos {
					destinos = append(destinos, scanner{*registro, campo.Nome, campo.Tipo})
				}
				return destinos
			},
		},
	}
}

type scanner struct {
	registro   Registro
	nome, tipo string
}

func (s scanner) Scan(val any) error {
	switch s.tipo {
	case "id", "inteiro":
		var n sql.NullInt64
		if err := n.Scan(val); err != nil {
			return err
		}
		if n.Valid {
			s.registro[s.nome] = n.Int64
		} else {
			s.registro[s.nome] = nil
		}
	case "data":
		// Go recebe DATETIME como time.Time ou texto, conforme o driver.
		if d, ok := val.(interface{ Format(string) string }); ok {
			s.registro[s.nome] = d.Format(formatoData)
			return nil
		}
		var d sql.NullString
		if err := d.Scan(val); err != nil {
			return err
		}
		if len(d.String) < len(formatoData) {
			return fmt.Errorf("data inesperada em %s", s.nome)
		}
		s.registro[s.nome] = strings.Replace(d.String[:len(formatoData)], " ", "T", 1)
	default:
		var texto sql.NullString
		if err := texto.Scan(val); err != nil {
			return err
		}
		s.registro[s.nome] = strings.TrimRight(texto.String, " ")
	}
	return nil
}

var configuracaoPagina = orm.PageSettings{Limit: 20, MaxLimit: 100}

func (c Cadastro) listar(ctx context.Context, r *Recurso, params url.Values, filtros ...orm.Condition) (Pagina, error) {
	q := c.tabela(r).Find().OrderByID()
	for _, filtro := range filtros {
		q = q.Where(filtro)
	}
	pag, err := q.Paginate(ctx, configuracaoPagina.Request(params))
	return Pagina{Registros: pag.Items, Paging: pag.Paging}, err
}

func (c Cadastro) filhos(ctx context.Context, r *Recurso, fk string, id int64) ([]Registro, error) {
	return c.tabela(r).Find().Where(igual(fk, id)).OrderByID().All(ctx)
}

func igual(coluna string, valor any) orm.Condition {
	return orm.Condition{SQL: "{this}." + coluna + " = ?", Args: []any{valor}}
}

func (c Cadastro) detalhe(ctx context.Context, r *Recurso, id int64) (Registro, error) {
	registro, err := c.tabela(r).Find().OneBy(ctx, "id", id)
	if err != nil {
		return nil, err
	}
	switch r.Nome {
	case "livros":
		links, err := c.filhos(ctx, recurso("autorias"), "livro_id", id)
		if err != nil {
			return nil, err
		}
		ids := make([]int64, 0, len(links))
		for _, link := range links {
			ids = append(ids, link["autor_id"].(int64))
		}
		registro["autor_ids"] = ids
	case "pedidos":
		itens, err := c.filhos(ctx, recurso("itens"), "pedido_id", id)
		if err != nil {
			return nil, err
		}
		registro["itens"] = itens
	}
	return registro, nil
}

func (c Cadastro) relacionados(ctx context.Context, origem *Recurso, id int64, nome string, params url.Values) (any, error) {
	for _, rel := range origem.relacoes() {
		if rel.Nome != nome {
			continue
		}
		lida, err := c.tabela(origem).Find().OneBy(ctx, "id", id)
		if err != nil {
			return nil, err
		}
		destino := recurso(rel.Destino)
		if rel.Direta {
			if lida[rel.Chave] == nil {
				return nil, nil
			}
			return c.tabela(destino).Find().OneBy(ctx, "id", lida[rel.Chave])
		}
		if !rel.Muitas {
			registro, err := c.tabela(destino).Find().OneBy(ctx, rel.Chave, id)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil
			}
			return registro, err
		}
		filtro := igual(rel.Chave, id)
		if rel.Juncao != "" {
			vinculo := orm.BelongsToMany[Registro, Registro]{
				Through: rel.Juncao, ForeignKey: rel.Alvo, TargetForeignKey: rel.Chave,
				Target: orm.Projection[Registro]{Name: origem.Tabela},
			}
			filtro = vinculo.Matching("id", id)
		}
		return c.listar(ctx, destino, params, filtro)
	}
	return nil, sql.ErrNoRows
}
