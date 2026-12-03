CREATE TABLE editora (
    id INT NOT NULL PRIMARY KEY,
    nome NVARCHAR(255) NOT NULL,
    website NVARCHAR(255) NOT NULL,
    cnpj VARCHAR(14) NOT NULL,
    endereco NVARCHAR(255) NOT NULL
);
CREATE TABLE autor (
    id INT NOT NULL PRIMARY KEY,
    nome NVARCHAR(255) NOT NULL
);
CREATE TABLE livro (
    id INT NOT NULL PRIMARY KEY,
    titulo NVARCHAR(255) NOT NULL,
    preco DECIMAL(18,2) NOT NULL,
    isbn VARCHAR(13) NOT NULL UNIQUE,
    edicao INT NOT NULL,
    ano_publicacao CHAR(4) NOT NULL,
    editora_id INT NOT NULL,
    FOREIGN KEY (editora_id) REFERENCES editora(id)
);
CREATE INDEX ix_livro_editora_id ON livro(editora_id, id);
CREATE TABLE autor_livro (
    id INT NOT NULL PRIMARY KEY,
    autor_id INT NOT NULL,
    livro_id INT NOT NULL,
    UNIQUE (autor_id, livro_id),
    FOREIGN KEY (autor_id) REFERENCES autor(id),
    FOREIGN KEY (livro_id) REFERENCES livro(id)
);
CREATE INDEX ix_autor_livro_livro_id ON autor_livro(livro_id, autor_id);
CREATE TABLE funcionario (
    id INT NOT NULL PRIMARY KEY,
    nome NVARCHAR(255) NOT NULL,
    cpf VARCHAR(11) NOT NULL,
    gerente_id INT NULL,
    FOREIGN KEY (gerente_id) REFERENCES funcionario(id)
);
CREATE INDEX ix_funcionario_gerente ON funcionario(gerente_id);
CREATE TABLE habilitacao (
    id INT NOT NULL PRIMARY KEY,
    numero VARCHAR(11) NOT NULL,
    categoria CHAR(2) NOT NULL,
    funcionario_id INT NOT NULL UNIQUE,
    FOREIGN KEY (funcionario_id) REFERENCES funcionario(id)
);
CREATE TABLE cliente (
    id INT NOT NULL PRIMARY KEY,
    nome NVARCHAR(255) NOT NULL,
    cpf VARCHAR(11) NOT NULL,
    telefone VARCHAR(20) NOT NULL
);
CREATE TABLE pedido (
    id INT NOT NULL PRIMARY KEY,
    data DATETIME NOT NULL,
    cliente_id INT NOT NULL,
    funcionario_id INT NOT NULL,
    FOREIGN KEY (cliente_id) REFERENCES cliente(id),
    FOREIGN KEY (funcionario_id) REFERENCES funcionario(id)
);
CREATE INDEX ix_pedido_cliente ON pedido(cliente_id);
CREATE INDEX ix_pedido_funcionario ON pedido(funcionario_id);
CREATE TABLE item_pedido (
    id INT NOT NULL PRIMARY KEY,
    pedido_id INT NOT NULL,
    livro_id INT NOT NULL,
    quantidade INT NOT NULL,
    UNIQUE (pedido_id, livro_id),
    FOREIGN KEY (pedido_id) REFERENCES pedido(id),
    FOREIGN KEY (livro_id) REFERENCES livro(id)
);
CREATE INDEX ix_item_pedido_livro ON item_pedido(livro_id);
CREATE TABLE nota_item (
    id INT NOT NULL PRIMARY KEY,
    item_id INT NOT NULL,
    funcionario_id INT NOT NULL,
    texto NVARCHAR(250) NOT NULL,
    FOREIGN KEY (item_id) REFERENCES item_pedido(id) ON DELETE CASCADE,
    FOREIGN KEY (funcionario_id) REFERENCES funcionario(id)
);
CREATE INDEX ix_nota_item ON nota_item(item_id);
CREATE TABLE devolucao (
    id INT NOT NULL PRIMARY KEY,
    pedido_id INT NOT NULL,
    quantidade INT NOT NULL CHECK (quantidade > 0),
    FOREIGN KEY (pedido_id) REFERENCES pedido(id)
);
CREATE INDEX ix_devolucao_pedido ON devolucao(pedido_id);
CREATE TABLE tarifa_editora (
    editora_id INT NOT NULL,
    vigente_em DATE NOT NULL,
    valor DECIMAL(18,4) NOT NULL,
    ativa BIT NOT NULL,
    observacao NVARCHAR(500) NULL,
    PRIMARY KEY (editora_id, vigente_em),
    FOREIGN KEY (editora_id) REFERENCES editora(id)
);
