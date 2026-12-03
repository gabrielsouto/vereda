# Livraria

O exemplo implementa os cadastros das nove tabelas da livraria, com registros sintéticos em Go e em CakePHP 5.4.5. O esquema preserva as colunas, chaves estrangeiras e restrições de unicidade do dump. Os identificadores e demais dados são gerados para o laboratório.

## Executar em Go

Na raiz do repositório, use Go 1.26 ou superior.

```powershell
go -C examples/livraria test -v ./...
go -C examples/livraria run .
```

Sem configuração de banco, a aplicação abre um SQLite em memória com 40 livros e permite editar pela [interface local](http://127.0.0.1:8090/). Os dados dessa sessão duram até o servidor parar. Em outro terminal, também é possível consultar as rotas em JSON.

```powershell
curl.exe 'http://127.0.0.1:8090/livros?page=1&limit=4'
curl.exe 'http://127.0.0.1:8090/funcionarios'
curl.exe 'http://127.0.0.1:8090/pedidos/1'
curl.exe 'http://127.0.0.1:8090/pedidos/1/grafo?estrategia=subquery&minimo=2&notas_de=3'
curl.exe 'http://127.0.0.1:8090/relatorios/livros-por-editora?ano=2002'
curl.exe 'http://127.0.0.1:8090/relatorios/precos-por-editora?editoras=1,10&teto=30'
curl.exe 'http://127.0.0.1:8090/relatorios/movimentos-por-cliente?unicos=1&limit=1'
curl.exe 'http://127.0.0.1:8090/tarifas/1/2025-01-02'
```

O relatório de preços aceita uma lista de IDs em `editoras`. O parâmetro vazio retorna uma lista vazia. Use `titulo` para texto literal e `padrao` para um padrão SQL `LIKE`. Quando ambos estão presentes, um livro pode atender a qualquer um deles. `teto` limita a média a um valor inteiro e mantém as editoras cujas estatísticas são nulas porque nenhum livro corresponde aos filtros.

O relatório de movimentos usa a tabela fictícia `devolucao`, criada ao preparar uma base nova. Por padrão, cada pedido e cada devolução contam no total. Com `unicos=1`, cada pedido conta uma vez. `unidades` filtra a quantidade mínima de cada devolução, `minimo` filtra o total de movimentos por cliente e `cliente` aceita um padrão `LIKE` para o nome. `page` e `limit` paginam os grupos por cliente.

A base nova também cria `tarifa_editora` para o exemplo de chave composta. O valor monetário de `/tarifas/{editora}/{data}` vem como texto decimal. Com a escrita habilitada, `PUT` nessa rota recebe `{"observacao":"Ajuste"}` e `POST /tarifas/lote` recebe os limites das operações e as novas tarifas.

```json
{
  "editora_id": 1,
  "desativar_ate": "2025-06-30",
  "excluir_ate": "2025-01-01",
  "inserir": [
    {"vigente_em": "2026-02-01", "valor": "0.0010", "ativa": true, "observacao": null}
  ]
}
```

O lote desativa as tarifas vigentes até o primeiro limite, exclui as inativas até o segundo e insere as novas. A resposta tem `atualizadas`, `excluidas` e `inseridas`. Uma falha na gravação reverte o lote inteiro. [Contrato e comparação com CakePHP](../../docs/paridade-cakephp.md#tipos-chaves-compostas-e-lotes-de-tarifas)

`GET /pedidos/{id}/grafo` traz o responsável, os itens e as notas dos itens. Use `estrategia=select` ou `estrategia=subquery` para carregar a mesma projeção. `minimo` filtra a quantidade dos itens e `notas_de` filtra pelo funcionário que escreveu a nota. Os filtros preservam a raiz. A tabela fictícia `nota_item` vem nas bases novas.

Com a escrita habilitada, `PUT /pedidos/{id}/grafo` altera o responsável e as coleções enviadas. Omitir `itens` ou `notas` preserva a coleção correspondente. Enviar `[]` a limpa. Ao enviar itens, use `livro_id` para identificar cada item dentro do pedido.

```json
{
  "funcionario_id": 3,
  "itens": [
    {"livro_id": 1, "quantidade": 2, "notas": [{"funcionario_id": 3, "texto": "Conferir a embalagem"}]}
  ]
}
```

## Validar Go e CakePHP nos dois bancos

Execute o comando na raiz do repositório com Docker Desktop em execução, Go, PowerShell e Python 3.

```powershell
.\scripts\validar-livraria.ps1
```

O script cria uma base fictícia com 40 livros em cada motor do laboratório, sobe Go e CakePHP em portas locais temporárias e compara listagens, relatório por editora, CRUD e relacionamentos. Os contêineres das aplicações são removidos ao final. As bases ficam no laboratório para inspeção. Para rodar só no SQL Server, use `-Motor sqlserver`. Para alterar a quantidade de livros, use `-Livros`.

## Consultar o mesmo banco em Go e CakePHP

O script do laboratório prepara uma base isolada com 20 mil livros, 200 autores e 20 editoras. O comando imprime o nome da base criada. Use `-Escrita` para habilitar os cadastros e dar permissão de gravação ao usuário do laboratório nessa base. Uma base nova recebe todos os campos necessários ao cadastro. As URLs de leitura da v0.1.0 também funcionam com as bases preparadas naquela versão.

```powershell
.\scripts\livraria-local.ps1 -Escrita
go -C examples/livraria run .
```

Para rodar ambos a partir de uma única sessão de terminal e compartilhar as variáveis da base, use contêineres. Execute o script de preparação uma vez, antes dos comandos abaixo, sem iniciar o `go run`. Para o SQL Server, substitua o host publicado pela porta interna. Os argumentos `-e` transferem a variável do processo sem escrever a senha na linha de comando.

```powershell
docker build -f examples/livraria/Dockerfile -t vereda-livraria-go:cadastro .
docker build -f reference/livraria/Dockerfile -t vereda-livraria-cake:cadastro .
$env:LIVRARIA_SQLSERVER_DSN = $env:LIVRARIA_SQLSERVER_DSN.Replace('127.0.0.1:11433', 'sqlserver:1433')
docker run -d --rm --name vereda-cadastro-go --network vereda_default -p 127.0.0.1:8091:8080 -e LIVRARIA_SQLSERVER_DSN -e LIVRARIA_ESCRITA vereda-livraria-go:cadastro
docker run -d --rm --name vereda-cadastro-cake --network vereda_default -p 127.0.0.1:8791:8080 -e LIVRARIA_SQLSERVER_DSN -e LIVRARIA_ESCRITA vereda-livraria-cake:cadastro
python scripts/comparar-livraria.py --go 8091 --cake 8791 --relatorios --precos --movimentos --escrita
```

Para MySQL, use `.\scripts\livraria-local.ps1 -Motor mysql -Escrita`. Nos comandos em contêineres, troque `127.0.0.1:13306` por `mysql:3306` em `LIVRARIA_MYSQL_DSN` (Go) e `LIVRARIA_MYSQL_URL` (CakePHP) e passe a variável correspondente com `-e`. Para usar uma amostra menor, passe `-Livros 40` na preparação e `--livros 40` no comparador.

## Operar os cadastros

Abra a página inicial da aplicação [Go](http://127.0.0.1:8091/) ou [CakePHP](http://127.0.0.1:8791/) quando usar os contêineres. Escolha um cadastro na lateral para listar, abrir, criar, editar e excluir registros. Na ficha, cada botão de relacionamento abre o destino ou a lista de registros ligados. Um campo de chave estrangeira aceita o ID exibido no cadastro correspondente e mostra o nome que encontrou. Para encerrar as duas aplicações, use `docker stop vereda-cadastro-go vereda-cadastro-cake`.

| Cadastro | Relações que podem ser conferidas na interface |
| --- | --- |
| Editoras | Livros publicados por cada editora. |
| Autores e autorias | Livros de cada autor e a linha de vínculo com o livro e o autor. |
| Livros | Editora, autores, vínculos e itens de pedido do livro. |
| Clientes | Pedidos de cada cliente. |
| Funcionários | Gerente opcional, subordinados, habilitação opcional e pedidos atendidos. |
| Habilitações | Funcionário titular. O par admite uma habilitação por funcionário. |
| Pedidos | Cliente, funcionário e coleção de itens. |
| Itens | Pedido e livro, com quantidade. Cada livro aparece uma vez por pedido. |

No formulário de um livro, informe ou remova autores. No de um pedido, inclua, edite ou remova itens. Uma gravação inválida reverte tanto o registro principal quanto suas alterações de vínculos. Os bancos impedem excluir registros ainda referenciados. Para excluir um pedido com itens, por exemplo, primeiro remova os itens na edição.

## Contrato da API de cadastro

| Método e URL | Resultado |
| --- | --- |
| `GET /api/catalogo` | Campos, recursos, relações e estado da escrita. |
| `GET /api/{recurso}` | Lista paginada em `registros` e `paging`, ordenada por ID por padrão. |
| `GET /api/{recurso}/{id}` | Registro completo. Livros incluem `autor_ids` e pedidos incluem `itens`. |
| `GET /api/{recurso}/{id}/relacoes/{relacao}` | Objeto, `null` ou lista paginada, conforme a relação. |
| `POST /api/{recurso}` | Cria um registro e devolve `201` com `Location`. |
| `PUT /api/{recurso}/{id}` | Atualiza os campos do registro e devolve `200`. |
| `DELETE /api/{recurso}/{id}` | Exclui e devolve `204`, ou `409` quando há referências. |

Use `editoras`, `autores`, `livros`, `autorias`, `clientes`, `funcionarios`, `habilitacoes`, `pedidos` ou `itens` como recurso. O preço vai como texto decimal com duas casas. A data e hora do pedido usam `AAAA-MM-DDTHH:MM:SS`. Em `PUT`, envie os campos editáveis do registro. Quando `autor_ids` ou `itens` está presente, substitui a coleção, inclusive com `[]`. Omitir a coleção preserva os vínculos. Itens que permanecem no mesmo pedido e livro conservam seu ID.

O comparador `--escrita` cria, edita e exclui registros fictícios nos dois sentidos entre Go e CakePHP. Exercita 20 caminhos de relacionamento, as nove chaves estrangeiras, duplicidades, exclusões protegidas e rollback em pedidos e autorias. Também envia edições concorrentes da mesma coleção. Sem o sinalizador, o comparador usa somente as rotas de leitura.

## Gerar os cadastros com o Bake

O Bake lê as FKs que chegam à tabela. `habilitacao.funcionario_id` é única e gera `orm.HasOne` em `FuncionarioTable`. `item_pedido.pedido_id` admite vários registros e gera `orm.HasMany` em `PedidoTable`. A FK `funcionario.gerente_id` também gera um `HasMany`, com o nome `FuncionarioPorGerenteID` para identificar a associação à própria tabela.

Ao gerar o pedido, `cliente_id` e `funcionario_id` criam associações `BelongsTo`. O detalhe mostra links com os nomes de cliente e funcionário e lista os itens. O formulário oferece os nomes nos seletores. O gerente usa `OptionalBelongsTo` e o seletor **Sem vínculo** grava `NULL`. A gravação valida IDs de relações alteradas e devolve erro no campo quando a referência não existe.

Na entidade de funcionário, a habilitação é um ponteiro e vale `nil` quando ausente. No pedido, os itens são uma slice tipada, carregada em ordem de ID. O `Get` gerado chama `Contain` para preencher os campos da página de detalhe. Em outra action, é possível pedir as mesmas associações com `Find().Contain(...)`. Para editar um registro relacionado, use seu próprio cadastro.

Use uma cópia do CMS para navegar pelas páginas de detalhe geradas. A partir da raiz do repositório, prepare uma base fictícia de leitura e gere as tabelas, incluindo as entidades referenciadas e as rotas dos links.

```powershell
$raiz = (Get-Location).Path
$destino = Join-Path $env:TEMP ('vereda-bake-' + [guid]::NewGuid().ToString('N'))
Copy-Item -LiteralPath (Join-Path $raiz 'examples/cms') -Destination $destino -Recurse
go -C $destino mod edit "-replace=github.com/gabrielsouto/vereda=$raiz"
$bake = Join-Path $destino 'bake.exe'
go -C examples/cms build -o $bake ./cmd/bake

.\scripts\livraria-local.ps1 -Livros 40
$env:CMS_SQLSERVER_DSN = $env:LIVRARIA_SQLSERVER_DSN
foreach ($tabela in 'editora', 'autor', 'livro', 'autor_livro', 'funcionario',
    'habilitacao', 'cliente', 'pedido', 'item_pedido', 'nota_item', 'devolucao') {
    & $bake all $tabela --dir $destino
}
$env:CMS_HTTP_ADDR = '127.0.0.1:8088'
go -C $destino run .
```

Abra [funcionário com habilitação](http://127.0.0.1:8088/funcionario/view/2), [funcionário com subordinados](http://127.0.0.1:8088/funcionario/view/1), [pedido com itens](http://127.0.0.1:8088/pedido/view/1) ou [pedido vazio](http://127.0.0.1:8088/pedido/view/2).

O teste do gerador em SQLite pode ser repetido com `go -C examples/livraria test -run TestBakeRelacoes`.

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

O Vereda carrega vários `belongsTo` no mesmo SELECT. `HasMany` consulta um lote de chaves e suporta associações dos filhos por meio de `Contains`. `OptionalBelongsTo` e `HasOne` também carregam em lote, com `null` para o destino ausente. Em funcionários, o Cake usa dois `LEFT JOIN` no SELECT principal. Os testes HTTP em Go verificam esses contratos, o CRUD e as transações. Os benchmarks cobrem a listagem de livros, a consulta de um pedido e a criação de um pedido com dois itens. [Relatório do benchmark](../../benchmark/README.md)
