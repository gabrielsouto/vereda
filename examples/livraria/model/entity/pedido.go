package entity

type Pessoa struct {
	ID   int64  `json:"id"`
	Nome string `json:"nome"`
}

type Funcionario struct {
	Pessoa
	GerenteID   *int64       `json:"gerente_id"`
	Gerente     *Pessoa      `json:"gerente"`
	Habilitacao *Habilitacao `json:"habilitacao"`
}

type Habilitacao struct {
	ID            int64  `json:"id"`
	Numero        string `json:"numero"`
	Categoria     string `json:"categoria"`
	FuncionarioID int64  `json:"-"`
}

type LivroDoPedido struct {
	ID     int64  `json:"id"`
	Titulo string `json:"titulo"`
}

type ItemPedido struct {
	ID         int64         `json:"id"`
	PedidoID   int64         `json:"-"`
	LivroID    int64         `json:"livro_id"`
	Quantidade int64         `json:"quantidade"`
	Livro      LivroDoPedido `json:"livro"`
}

type Pedido struct {
	ID            int64        `json:"id"`
	ClienteID     int64        `json:"cliente_id"`
	FuncionarioID int64        `json:"funcionario_id"`
	Cliente       Pessoa       `json:"cliente"`
	Funcionario   Pessoa       `json:"funcionario"`
	Itens         []ItemPedido `json:"itens"`
}
