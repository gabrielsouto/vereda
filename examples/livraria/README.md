# Livraria

O exemplo reutiliza as relações do esquema da livraria e cria registros sintéticos. O schema preserva as chaves estrangeiras e as cardinalidades. Os dados e identificadores pessoais do dump de origem ficam fora deste projeto.

## Executar em Go

Na raiz do repositório, use Go 1.26 ou superior.

```powershell
go -C examples/livraria test -v ./...
go -C examples/livraria run .
```

Sem configuração de banco, a aplicação cria um SQLite em memória com 40 livros. Abra em outro terminal.

```powershell
curl.exe 'http://127.0.0.1:8090/livros?page=1&limit=4'
curl.exe 'http://127.0.0.1:8090/funcionarios'
curl.exe 'http://127.0.0.1:8090/pedidos/1'
```

## Consultar o mesmo banco em Go e CakePHP

O script do laboratório prepara uma base isolada com 20 mil livros, 200 autores e 20 editoras. As aplicações se conectam como usuário com permissão de leitura nessa base. O comando imprime o nome da base criada.

```powershell
.\scripts\livraria-local.ps1
go -C examples/livraria run .
```

Para rodar ambos a partir de uma única sessão de terminal e compartilhar as variáveis da base, use contêineres. Execute o script de preparação uma vez, antes dos comandos abaixo, sem iniciar o `go run`. Para o SQL Server, substitua o host publicado pela porta interna. Os argumentos `-e` transferem a variável do processo sem escrever a senha na linha de comando.

```powershell
docker build -f examples/livraria/Dockerfile -t vereda-livraria-go:bench .
docker build -t vereda-livraria-cake:bench reference/livraria
$env:LIVRARIA_SQLSERVER_DSN = $env:LIVRARIA_SQLSERVER_DSN.Replace('127.0.0.1:11433', 'sqlserver:1433')
docker run -d --rm --name vereda-livraria-go --network vereda_default -p 127.0.0.1:8090:8080 -e LIVRARIA_SQLSERVER_DSN vereda-livraria-go:bench
docker run -d --rm --name vereda-livraria-cake --network vereda_default -p 127.0.0.1:8790:8080 -e LIVRARIA_SQLSERVER_DSN vereda-livraria-cake:bench
python scripts/comparar-livraria.py
docker stop vereda-livraria-go vereda-livraria-cake
```

Para MySQL, use `.\scripts\livraria-local.ps1 -Motor mysql`. Nos comandos em contêineres, troque `127.0.0.1:13306` por `mysql:3306` em `LIVRARIA_MYSQL_DSN` (Go) e `LIVRARIA_MYSQL_URL` (CakePHP) e passe a variável correspondente com `-e`. O comparador não precisa de credenciais.

## Actions lado a lado

| Rota | Go | CakePHP 5.4.5 |
| --- | --- | --- |
| `GET /livros` | [LivrosController.Index](controller/livros.go) | [LivrosController::index](../../reference/livraria/src/Controller/LivrosController.php) |
| `GET /funcionarios` | [FuncionariosController.Index](controller/funcionarios.go) | [FuncionariosController::index](../../reference/livraria/src/Controller/FuncionariosController.php) |
| `GET /pedidos/{id}` | [PedidosController.View](controller/pedidos.go) | [PedidosController::view](../../reference/livraria/src/Controller/PedidosController.php) |

Tanto no CakePHP como no Vereda, a action pede as associações e a Table descreve as chaves. O Cake infere o mapeamento de colunas. O Go declara a projeção e os campos de destino do `Scan` na Table. O filtro `editora_id` aceita um inteiro positivo. Os livros e seus autores saem em ordem crescente de ID, inclusive quando o cliente envia outro campo de ordenação. [LivrosTable em Go](model/table/livros.go) · [LivrosTable em CakePHP](../../reference/livraria/src/Model/Table/LivrosTable.php)

O trecho central da leitura no CakePHP usa o paginator do controller. A action de referência também limita as colunas para alinhar o JSON.

```php
$query = $this->fetchTable('Livros')->find()
    ->contain(['Editoras', 'Autores'])
    ->orderBy(['Livros.id' => 'ASC']);
$livros = $this->paginate($query);
```

Em Go, a Table entrega uma consulta tipada e o paginator recebe o contexto e a página solicitada.

```go
q := c.Livros.Find().Contain(c.Livros.Editoras, c.Livros.Autores).OrderByID()
page, err := q.Paginate(ctx, req)
```

O Vereda carrega vários `belongsTo` no mesmo SELECT. `HasMany` consulta um lote de chaves e suporta associações dos filhos por meio de `Contains`. `OptionalBelongsTo` e `HasOne` também carregam em lote, com `null` para o destino ausente. Em funcionários, o Cake usa dois `LEFT JOIN` no SELECT principal. Os testes HTTP em Go distinguem `null`, lista vazia e `404` e verificam as consultas usadas nas três rotas. [Relatório do benchmark](../../benchmark/README.md)
