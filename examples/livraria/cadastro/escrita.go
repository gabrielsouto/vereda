package cadastro

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gabrielsouto/vereda/orm"
	"github.com/gabrielsouto/vereda/validation"
)

const formatoData = "2006-01-02T15:04:05"

var digitos = regexp.MustCompile(`^[0-9]+$`)
var preco = regexp.MustCompile(`^(0|[1-9][0-9]{0,15})\.[0-9]{2}$`)

type Entrada map[string]json.RawMessage

func valido(numero int64) bool { return numero > 0 && numero <= math.MaxInt32 }

func validarValor(campo Campo, raw json.RawMessage) (any, string) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		if campo.Opcional {
			return nil, ""
		}
		return nil, "Campo obrigatório"
	}
	switch campo.Tipo {
	case "id", "inteiro":
		var valor int64
		if json.Unmarshal(raw, &valor) == nil && valido(valor) {
			return valor, ""
		}
		return nil, "Informe um inteiro positivo"
	}
	var valor string
	if json.Unmarshal(raw, &valor) != nil {
		return nil, "Informe um texto"
	}
	valor = strings.TrimSpace(valor)
	switch campo.Tipo {
	case "texto":
		if valor == "" || utf8.RuneCountInString(valor) > campo.Limite {
			return nil, "Texto vazio ou acima do limite"
		}
	case "digitos":
		if len(valor) != campo.Limite || !digitos.MatchString(valor) {
			return nil, "Informe a quantidade de dígitos exigida"
		}
	case "decimal":
		if !preco.MatchString(valor) {
			return nil, "Informe um valor com duas casas decimais"
		}
	case "data":
		if data, err := time.Parse(formatoData, valor); err != nil || data.Year() < 1753 || data.Format(formatoData) != valor {
			return nil, "Informe data e hora no formato AAAA-MM-DDTHH:MM:SS"
		}
	}
	return valor, ""
}

func invalidar(campo, mensagem string) error {
	errs := validation.Errors{}
	errs.Add(campo, "invalido", mensagem)
	return errs.Err()
}

func (c Cadastro) colunas(ctx context.Context, r *Recurso, entrada Entrada) ([]orm.Column, error) {
	colunas := make([]orm.Column, 0, len(r.Campos))
	errs := validation.Errors{}
	for _, campo := range r.Campos {
		valor, mensagem := validarValor(campo, entrada[campo.Nome])
		if mensagem == "" && campo.Destino != "" && valor != nil {
			destino := recurso(campo.Destino).Tabela
			regra := c.tabela(r).ExistsIn(campo.Nome, valor, destino, "invalido", "A referência não existe")
			if err := regra.Apply(ctx, errs); err != nil {
				return nil, err
			}
		}
		if mensagem != "" {
			errs.Add(campo.Nome, "invalido", mensagem)
		}
		colunas = append(colunas, orm.Column{Name: campo.Nome, Value: valor})
	}
	return colunas, errs.Err()
}

func (c Cadastro) salvar(ctx context.Context, r *Recurso, id int64, entrada Entrada) (Registro, error) {
	type gravacao struct {
		id       int64
		registro Registro
	}
	plan := orm.SavePlan[gravacao]{
		Save: func(ctx context.Context, tx orm.Queryer, g *gravacao) error {
			dentro := Cadastro{tx, c.dialeto}
			tabela := dentro.tabela(r)
			if g.id != 0 {
				if err := dentro.travarAgregado(ctx, r, g.id); err != nil {
					return err
				}
				if _, err := tabela.Find().OneBy(ctx, "id", g.id); err != nil {
					return err
				}
			}
			colunas, err := dentro.colunas(ctx, r, entrada)
			if err != nil {
				return err
			}
			if g.id == 0 {
				g.id, err = tabela.InsertID(ctx, colunas...)
				return err
			}
			return tabela.UpdateByID(ctx, g.id, colunas...)
		},
		AfterSave: func(ctx context.Context, tx orm.Queryer, g *gravacao) error {
			dentro := Cadastro{tx, c.dialeto}
			var err error
			g.registro, err = dentro.detalhe(ctx, r, g.id)
			return err
		},
	}
	switch {
	case r.Nome == "livros" && entrada["autor_ids"] != nil:
		plan.Associations = append(plan.Associations, func(ctx context.Context, tx orm.Queryer, g *gravacao) error {
			return (Cadastro{tx, c.dialeto}).salvarAutores(ctx, g.id, entrada["autor_ids"])
		})
	case r.Nome == "pedidos" && entrada["itens"] != nil:
		plan.Associations = append(plan.Associations, func(ctx context.Context, tx orm.Queryer, g *gravacao) error {
			return (Cadastro{tx, c.dialeto}).salvarItens(ctx, g.id, entrada["itens"])
		})
	}
	salvo, err := orm.SaveGraph(ctx, c.db, gravacao{id: id}, plan)
	return salvo.registro, err
}

func (c Cadastro) travarAgregado(ctx context.Context, r *Recurso, id int64) error {
	// Adquire o bloqueio antes da primeira leitura do pedido ou livro.
	// Assim duas substituições concorrentes da mesma coleção não se misturam.
	if r.Nome != "pedidos" && r.Nome != "livros" {
		return nil
	}
	coluna := r.Campos[0].Nome
	_, err := c.db.ExecContext(ctx, "UPDATE "+r.Tabela+" SET "+coluna+" = "+coluna+" WHERE id = @pk", sql.Named("pk", id))
	return err
}

func (c Cadastro) salvarAutores(ctx context.Context, livro int64, raw json.RawMessage) error {
	var ids []int64
	if json.Unmarshal(raw, &ids) != nil || ids == nil {
		return invalidar("autor_ids", "Informe uma lista de autores")
	}
	tabela := c.tabela(recurso("autorias"))
	atuais, err := c.filhos(ctx, recurso("autorias"), "livro_id", livro)
	if err != nil {
		return err
	}
	existentes := make(map[int64]bool, len(atuais))
	for _, atual := range atuais {
		autor := atual["autor_id"].(int64)
		if slices.Contains(ids, autor) {
			existentes[autor] = true
		} else if err := tabela.DeleteByID(ctx, atual["id"]); err != nil {
			return err
		}
	}
	visitados := make(map[int64]bool, len(ids))
	for _, autor := range ids {
		if !valido(autor) || visitados[autor] {
			return invalidar("autor_ids", "Informe autores distintos com IDs válidos")
		}
		visitados[autor] = true
		if existentes[autor] {
			continue
		}
		ok, err := c.tabela(recurso("autores")).ExistsBy(ctx, "id", autor)
		if err != nil {
			return err
		}
		if !ok {
			return invalidar("autor_ids", "A referência não existe")
		}
		if err := tabela.Insert(ctx, orm.Column{Name: "livro_id", Value: livro}, orm.Column{Name: "autor_id", Value: autor}); err != nil {
			return err
		}
	}
	return nil
}

// ItemEntrada usa o livro para identificar o item dentro de um pedido.
type ItemEntrada struct {
	LivroID    int64 `json:"livro_id"`
	Quantidade int64 `json:"quantidade"`
}

func (c Cadastro) salvarItens(ctx context.Context, pedido int64, raw json.RawMessage) error {
	var itens []ItemEntrada
	if json.Unmarshal(raw, &itens) != nil || itens == nil {
		return invalidar("itens", "Informe uma lista de itens")
	}
	tabela := c.tabela(recurso("itens"))
	atuais, err := c.filhos(ctx, recurso("itens"), "pedido_id", pedido)
	if err != nil {
		return err
	}
	existentes := make(map[int64]int64, len(atuais))
	for _, atual := range atuais {
		existentes[atual["livro_id"].(int64)] = atual["id"].(int64)
	}
	visitados := make(map[int64]bool, len(itens))
	for _, item := range itens {
		if !valido(item.LivroID) || !valido(item.Quantidade) || visitados[item.LivroID] {
			return invalidar("itens", "Informe livros distintos e quantidades positivas")
		}
		visitados[item.LivroID] = true
		quantidade := orm.Column{Name: "quantidade", Value: item.Quantidade}
		if id, ok := existentes[item.LivroID]; ok {
			if err := tabela.UpdateByID(ctx, id, quantidade); err != nil {
				return err
			}
			continue
		}
		ok, err := c.tabela(recurso("livros")).ExistsBy(ctx, "id", item.LivroID)
		if err != nil {
			return err
		}
		if !ok {
			return invalidar("itens", "A referência não existe")
		}
		if err := tabela.Insert(ctx, orm.Column{Name: "pedido_id", Value: pedido},
			orm.Column{Name: "livro_id", Value: item.LivroID}, quantidade); err != nil {
			return err
		}
	}
	for _, atual := range atuais {
		if !visitados[atual["livro_id"].(int64)] {
			if err := tabela.DeleteByID(ctx, atual["id"]); err != nil {
				return err
			}
		}
	}
	return nil
}
