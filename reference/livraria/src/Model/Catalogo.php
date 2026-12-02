<?php
declare(strict_types=1);

namespace App\Model;

/** Campos editáveis e caminhos de navegação do cadastro da livraria. */
final class Catalogo
{
    public static function recursos(): array
    {
        return [
            'editoras' => self::recurso('Editoras', 'Editoras', [
                self::campo('nome', 'Nome', 'texto', 255), self::campo('website', 'Site', 'texto', 255),
                self::campo('cnpj', 'CNPJ', 'digitos', 14), self::campo('endereco', 'Endereço', 'texto', 255),
            ], [self::relacao('livros', 'Livros publicados', 'livros', 'editora_id')]),
            'autores' => self::recurso('Autores', 'Autores', [self::campo('nome', 'Nome', 'texto', 255)], [
                self::relacao('livros', 'Livros', 'livros', 'autor_id') + ['juncao' => 'AutorLivro', 'alvo' => 'livro_id'],
                self::relacao('vinculos', 'Vínculos de autoria', 'autorias', 'autor_id'),
            ]),
            'livros' => self::recurso('Livros', 'Livros', [
                self::campo('titulo', 'Título', 'texto', 255), self::campo('preco', 'Preço', 'decimal'),
                self::campo('isbn', 'ISBN', 'digitos', 13), self::campo('edicao', 'Edição', 'inteiro'),
                self::campo('ano_publicacao', 'Ano de publicação', 'digitos', 4),
                self::fk('editora_id', 'Editora', 'editoras'),
            ], [
                self::relacao('autores', 'Autores', 'autores', 'livro_id') + ['juncao' => 'AutorLivro', 'alvo' => 'autor_id'],
                self::relacao('vinculos', 'Vínculos de autoria', 'autorias', 'livro_id'),
                self::relacao('itens', 'Itens de pedidos', 'itens', 'livro_id'),
            ]),
            'autorias' => self::recurso('AutorLivro', 'Autorias', [
                self::fk('autor_id', 'Autor', 'autores'), self::fk('livro_id', 'Livro', 'livros'),
            ]),
            'clientes' => self::recurso('Clientes', 'Clientes', [
                self::campo('nome', 'Nome', 'texto', 255), self::campo('cpf', 'CPF', 'digitos', 11),
                self::campo('telefone', 'Telefone', 'texto', 20),
            ], [self::relacao('pedidos', 'Pedidos', 'pedidos', 'cliente_id')]),
            'funcionarios' => self::recurso('Funcionarios', 'Funcionários', [
                self::campo('nome', 'Nome', 'texto', 255), self::campo('cpf', 'CPF', 'digitos', 11),
                self::fk('gerente_id', 'Gerente', 'funcionarios') + ['opcional' => true],
            ], [
                self::relacao('subordinados', 'Subordinados', 'funcionarios', 'gerente_id'),
                self::relacao('habilitacao', 'Habilitação', 'habilitacoes', 'funcionario_id', false),
                self::relacao('pedidos', 'Pedidos atendidos', 'pedidos', 'funcionario_id'),
            ]),
            'habilitacoes' => self::recurso('Habilitacoes', 'Habilitações', [
                self::campo('numero', 'Número da habilitação', 'digitos', 11),
                self::campo('categoria', 'Categoria', 'texto', 2),
                self::fk('funcionario_id', 'Funcionário', 'funcionarios'),
            ]),
            'pedidos' => self::recurso('Pedidos', 'Pedidos', [
                self::campo('data', 'Data e hora', 'data'), self::fk('cliente_id', 'Cliente', 'clientes'),
                self::fk('funcionario_id', 'Funcionário', 'funcionarios'),
            ], [self::relacao('itens', 'Itens do pedido', 'itens', 'pedido_id')]),
            'itens' => self::recurso('Itens', 'Itens de pedido', [
                self::fk('pedido_id', 'Pedido', 'pedidos'), self::fk('livro_id', 'Livro', 'livros'),
                self::campo('quantidade', 'Quantidade', 'inteiro'),
            ]),
        ];
    }

    private static function campo(string $nome, string $rotulo, string $tipo, ?int $limite = null): array
    {
        return compact('nome', 'rotulo', 'tipo') + ($limite === null ? [] : compact('limite'));
    }

    private static function fk(string $nome, string $rotulo, string $destino): array
    {
        return self::campo($nome, $rotulo, 'id') + compact('destino');
    }

    private static function relacao(string $nome, string $rotulo, string $destino, string $chave, bool $muitas = true): array
    {
        return compact('nome', 'rotulo', 'destino', 'chave', 'muitas');
    }

    private static function recurso(string $tabela, string $rotulo, array $campos, array $relacoes = []): array
    {
        foreach ($campos as $campo) {
            if (isset($campo['destino'])) {
                $nome = substr($campo['nome'], 0, -3);
                $relacoes[] = self::relacao($nome, $campo['rotulo'], $campo['destino'], $campo['nome'], false)
                    + ['direta' => true];
            }
        }
        return compact('tabela', 'rotulo', 'campos', 'relacoes');
    }
}
