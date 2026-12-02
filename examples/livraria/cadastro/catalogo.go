// Package cadastro implementa a API de manutenção das tabelas da livraria.
package cadastro

import "strings"

// Campo descreve a entrada e o tipo publicado no JSON do cadastro.
type Campo struct {
	Nome     string `json:"nome"`
	Rotulo   string `json:"rotulo"`
	Tipo     string `json:"tipo"`
	Limite   int    `json:"limite,omitempty"`
	Destino  string `json:"destino,omitempty"`
	Opcional bool   `json:"opcional,omitempty"`
}

type Relacao struct {
	Nome    string `json:"nome"`
	Rotulo  string `json:"rotulo"`
	Destino string `json:"destino"`
	// Chave da tabela principal, da tabela de destino ou da junção.
	Chave  string `json:"-"`
	Muitas bool   `json:"muitas"`
	Juncao string `json:"-"`
	Alvo   string `json:"-"`
	Direta bool   `json:"-"`
}

type Recurso struct {
	Nome     string    `json:"nome"`
	Rotulo   string    `json:"rotulo"`
	Tabela   string    `json:"-"`
	Campos   []Campo   `json:"campos"`
	Relacoes []Relacao `json:"relacoes"`
}

func texto(nome, rotulo string, limite int) Campo {
	return Campo{Nome: nome, Rotulo: rotulo, Tipo: "texto", Limite: limite}
}

func chave(nome, rotulo, destino string) Campo {
	return Campo{Nome: nome, Rotulo: rotulo, Tipo: "id", Destino: destino}
}

func filhos(nome, rotulo, destino, fk string) Relacao {
	return Relacao{Nome: nome, Rotulo: rotulo, Destino: destino, Chave: fk, Muitas: true}
}

// As referências para uma única linha vêm dos campos de chave estrangeira.
// As relações inversas têm seus próprios nomes, inclusive as ligações com atributos.
var catalogo = []*Recurso{
	{Nome: "editoras", Rotulo: "Editoras", Tabela: "editora", Campos: []Campo{
		texto("nome", "Nome", 255), texto("website", "Site", 255),
		{Nome: "cnpj", Rotulo: "CNPJ", Tipo: "digitos", Limite: 14}, texto("endereco", "Endereço", 255),
	}, Relacoes: []Relacao{filhos("livros", "Livros publicados", "livros", "editora_id")}},
	{Nome: "autores", Rotulo: "Autores", Tabela: "autor", Campos: []Campo{texto("nome", "Nome", 255)},
		Relacoes: []Relacao{
			{Nome: "livros", Rotulo: "Livros", Destino: "livros", Chave: "autor_id", Muitas: true, Juncao: "autor_livro", Alvo: "livro_id"},
			filhos("vinculos", "Vínculos de autoria", "autorias", "autor_id"),
		}},
	{Nome: "livros", Rotulo: "Livros", Tabela: "livro", Campos: []Campo{
		texto("titulo", "Título", 255), {Nome: "preco", Rotulo: "Preço", Tipo: "decimal"},
		{Nome: "isbn", Rotulo: "ISBN", Tipo: "digitos", Limite: 13},
		{Nome: "edicao", Rotulo: "Edição", Tipo: "inteiro"},
		{Nome: "ano_publicacao", Rotulo: "Ano de publicação", Tipo: "digitos", Limite: 4},
		chave("editora_id", "Editora", "editoras"),
	}, Relacoes: []Relacao{
		{Nome: "autores", Rotulo: "Autores", Destino: "autores", Chave: "livro_id", Muitas: true, Juncao: "autor_livro", Alvo: "autor_id"},
		filhos("vinculos", "Vínculos de autoria", "autorias", "livro_id"),
		filhos("itens", "Itens de pedidos", "itens", "livro_id"),
	}},
	{Nome: "autorias", Rotulo: "Autorias", Tabela: "autor_livro", Campos: []Campo{
		chave("autor_id", "Autor", "autores"), chave("livro_id", "Livro", "livros"),
	}},
	{Nome: "clientes", Rotulo: "Clientes", Tabela: "cliente", Campos: []Campo{
		texto("nome", "Nome", 255), {Nome: "cpf", Rotulo: "CPF", Tipo: "digitos", Limite: 11}, texto("telefone", "Telefone", 20),
	}, Relacoes: []Relacao{filhos("pedidos", "Pedidos", "pedidos", "cliente_id")}},
	{Nome: "funcionarios", Rotulo: "Funcionários", Tabela: "funcionario", Campos: []Campo{
		texto("nome", "Nome", 255), {Nome: "cpf", Rotulo: "CPF", Tipo: "digitos", Limite: 11},
		{Nome: "gerente_id", Rotulo: "Gerente", Tipo: "id", Destino: "funcionarios", Opcional: true},
	}, Relacoes: []Relacao{
		filhos("subordinados", "Subordinados", "funcionarios", "gerente_id"),
		{Nome: "habilitacao", Rotulo: "Habilitação", Destino: "habilitacoes", Chave: "funcionario_id"},
		filhos("pedidos", "Pedidos atendidos", "pedidos", "funcionario_id"),
	}},
	{Nome: "habilitacoes", Rotulo: "Habilitações", Tabela: "habilitacao", Campos: []Campo{
		{Nome: "numero", Rotulo: "Número da habilitação", Tipo: "digitos", Limite: 11},
		texto("categoria", "Categoria", 2), chave("funcionario_id", "Funcionário", "funcionarios"),
	}},
	{Nome: "pedidos", Rotulo: "Pedidos", Tabela: "pedido", Campos: []Campo{
		{Nome: "data", Rotulo: "Data e hora", Tipo: "data"},
		chave("cliente_id", "Cliente", "clientes"), chave("funcionario_id", "Funcionário", "funcionarios"),
	}, Relacoes: []Relacao{filhos("itens", "Itens do pedido", "itens", "pedido_id")}},
	{Nome: "itens", Rotulo: "Itens de pedido", Tabela: "item_pedido", Campos: []Campo{
		chave("pedido_id", "Pedido", "pedidos"), chave("livro_id", "Livro", "livros"), {Nome: "quantidade", Rotulo: "Quantidade", Tipo: "inteiro"},
	}},
}

func recurso(nome string) *Recurso {
	for _, item := range catalogo {
		if item.Nome == nome {
			return item
		}
	}
	return nil
}

func (r Recurso) relacoes() []Relacao {
	relacoes := append([]Relacao{}, r.Relacoes...)
	for _, c := range r.Campos {
		if c.Destino != "" {
			relacoes = append(relacoes, Relacao{
				Nome: strings.TrimSuffix(c.Nome, "_id"), Rotulo: c.Rotulo,
				Destino: c.Destino, Chave: c.Nome, Direta: true,
			})
		}
	}
	return relacoes
}
