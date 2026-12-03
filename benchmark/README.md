# Benchmarks locais do Vereda

## Repetição após as cinco entregas · 2 de dezembro de 2026

Vereda no commit `167c4a6`, Go 1.27.4 e CakePHP 5.4.5 no mesmo SQL Server 2025 Enterprise Developer, build 17.0.5065.9. Todas as **99.119 respostas cronometradas** passaram na validação, incluindo **9.600 criações de pedidos** conferidas no banco. A tabela mostra a mediana de quatro rodadas por aplicação em cada cenário. Cada célula de desempenho traz **Go / CakePHP**.

| Fluxo | Clientes | p95 (ms) | Vazão (req/s) | Memória (MiB) | SQL por requisição nas duas versões |
| --- | ---: | ---: | ---: | ---: | --- |
| CMS · `GET /articles` | 1 | 27,26 / 50,11 | 138,27 / 30,81 | 60,01 / 40,53 | 2 SELECT |
| CMS · artigos por tag e autor | 1 | 25,70 / 51,30 | 147,55 / 29,24 | 37,53 / 33,55 | 2 SELECT |
| Livraria · listagem de livros | 1 | 27,80 / 35,17 | 107,67 / 60,75 | 13,62 / 77,94 | 3 SELECT |
| Livraria · listagem de livros | 4 | 20,91 / 42,59 | 349,29 / 168,12 | 13,68 / 131,82 | 3 SELECT |
| Livraria · consulta de pedido | 1 | 23,73 / 32,49 | 158,83 / 77,32 | 12,87 / 58,11 | 2 SELECT |
| Livraria · consulta de pedido | 4 | 9,75 / 28,22 | 604,18 / 247,35 | 13,47 / 105,09 | 2 SELECT |
| Livraria · criação de pedido | 1 | 33,12 / 44,98 | 66,40 / 36,78 | 12,80 / 166,65 | 7 SELECT + 3 INSERT |
| Livraria · criação de pedido | 4 | 32,74 / 68,24 | 187,47 / 94,67 | 11,84 / 231,50 | 7 SELECT + 3 INSERT |

A listagem padrão do CMS devolveu 435 bytes. A rota nova `/articles?tag=go&author=lia%40example.org&limit=1` devolveu 257 bytes e exercitou a composição dos finders. As duas rotas usaram a mesma base com três artigos e dois autores. O teste da livraria usou bases novas com 20 mil livros, verificou a mesma resposta e conferiu o pedido e os dois itens gravados. Os cenários rodaram em sequência.

No CMS, o Go entregou **4,49×** a vazão do CakePHP na listagem padrão e **5,05×** na filtrada, com RSS mediano mais alto em ambas. Na livraria, com quatro clientes, o Go entregou **2,08×** a vazão na listagem, **2,44×** na consulta de pedido e **1,98×** na criação. Os eventos auxiliares do driver ficaram fora da coluna de SQL. Na criação de pedidos, a auditoria registrou um evento auxiliar por requisição em Go e dez em CakePHP.

O CMS mede o RSS do processo no Windows (PHP 8.2.23 com OPcache). A livraria mede o contêiner inteiro no Docker/WSL2 (PHP 8.2.36, cinco processos PHP, quatro CPUs por aplicação). A escrita usa `READ_COMMITTED_SNAPSHOT ON` na base fictícia compartilhada. Esses resultados comparam as duas aplicações nos cenários medidos. As rodadas históricas foram feitas em outros momentos e servem como referência.

Dados por rodada e eventos SQL. [Artigos](resultado-pos-entregas-articles.json) · [Finders](resultado-pos-entregas-finders.json) · [Livros](resultado-pos-entregas-livraria.json) · [Pedidos](resultado-pos-entregas-pedidos.json)

## Consulta e criação de pedidos em SQL Server

### Resultado de 2 de dezembro de 2026

| Fluxo | Clientes simultâneos | Aplicação | p95 | Vazão | Memória do contêiner |
| --- | ---: | --- | ---: | ---: | ---: |
| Consulta | 1 | Vereda em Go | 24,29 ms | 160,09 req/s | 9,21 MiB |
| Consulta | 1 | CakePHP | 31,73 ms | 70,85 req/s | 58,35 MiB |
| Consulta | 4 | Vereda em Go | 10,03 ms | 602,59 req/s | 9,70 MiB |
| Consulta | 4 | CakePHP | 30,70 ms | 244,40 req/s | 136,10 MiB |
| Criação | 1 | Vereda em Go | 31,30 ms | 68,49 req/s | 9,34 MiB |
| Criação | 1 | CakePHP | 45,38 ms | 37,45 req/s | 220,63 MiB |
| Criação | 4 | Vereda em Go | 27,45 ms | 205,85 req/s | 9,88 MiB |
| Criação | 4 | CakePHP | 64,36 ms | 101,16 req/s | 287,90 MiB |

A tabela traz as medianas de quatro rodadas para cada combinação de fluxo, concorrência e aplicação. As 35.063 consultas e 9.600 criações cronometradas passaram na validação. Com quatro clientes, o Go teve 2,47 vezes a vazão do CakePHP na consulta e 2,03 vezes na criação. O p95 foi 67,3% menor na consulta e 57,4% menor na criação. Na criação com quatro clientes, houve duas amostras de memória por rodada em Go e três a quatro no CakePHP. As medianas do CakePHP nesse cenário variaram de 263,2 a 312,3 MiB. [Dados por rodada e eventos SQL](resultado-pedidos.json)

O SQL Server registrou **dois SELECT por consulta** e **sete SELECT e três INSERT por criação** em ambas as versões. Os eventos auxiliares observados no `rpc_completed` foram dois por consulta em cada aplicação e, na criação, um por requisição em Go (`sp_reset_connection`) e dez no CakePHP (`sp_unprepare`).

O ensaio rodou no Windows 11 com Docker Engine 29.9.3 e WSL2, em um Core i7-1065G7. O Docker tinha oito processadores lógicos disponíveis e 2,84 GiB de RAM. As versões foram SQL Server 2025 Enterprise Developer 17.0.5065.9, Go 1.27.4, CakePHP 5.4.5 e PHP 8.2.36 com PDO_SQLSRV 5.12.0. O contêiner CakePHP tinha cinco processos PHP, incluindo o principal. O Go usou um pool de até quatro conexões abertas e quatro ociosas. O PHP usou pooling do unixODBC e OPcache na CLI.

### Carga e equivalência

- **Consulta.** `GET /pedidos/1` retorna cliente, funcionário e dois itens em ordem crescente de ID, cada item com o título do livro. A carga consulta o mesmo pedido por oito segundos em cada rodada.
- **Criação.** `POST /api/pedidos` recebe o mesmo cliente, funcionário, data e dois itens em cada requisição. A API valida as referências, grava o pedido e os dois itens em uma transação e devolve `201`, `Location` e o pedido com os itens. Cada rodada faz 600 criações.

As duas aplicações compartilham o mesmo SQL Server, o mesmo esquema e a mesma base sintética com 20 mil livros. Antes de cronometrar, o script compara o JSON nos dois fluxos, o cabeçalho `Location` na criação e os dados efetivamente gravados. Toda resposta medida é validada. A cada rodada de escrita, o script confere todas as novas linhas no banco, apaga os pedidos e itens identificados pelas respostas e restaura a numeração das chaves. Cada rodada de escrita começa com os mesmos dois pedidos e dois itens. A verificação no banco e a restauração ficam fora do tempo medido.

Cada aplicação roda em um contêiner com limite de quatro CPUs. O cliente abre uma conexão HTTP local por requisição. São quatro pares de rodadas por fluxo e por nível de concorrência, com um e quatro clientes, alternando quem começa o par. Os contêineres permanecem ativos ao longo dos dois fluxos. A memória vem de amostras de `docker stats` do contêiner inteiro, incluindo os workers do PHP. A latência vai do início da requisição HTTP até a validação da resposta. A auditoria SQL captura 20 requisições por aplicação e nível de concorrência usando Extended Events. A auditoria é feita fora das rodadas cronometradas.

No ensaio preliminar com `READ COMMITTED` baseado em bloqueios, quatro criações simultâneas em Go causaram deadlock. O `system_health` registrou transações aguardando chaves da PK de `item_pedido` ao reler os itens do pedido. A medição usa `READ_COMMITTED_SNAPSHOT ON` na base fictícia compartilhada, com leituras de dados confirmados por versões de linha. A opção é ativada antes de iniciar as aplicações e fica registrada no resultado.

### Reproduzir a medição dos pedidos

Na raiz do projeto, com Go, Python 3, PowerShell e Docker Desktop em execução, prepare uma base nova para a escrita.

```powershell
.\scripts\livraria-local.ps1 -Escrita
docker build -f examples/livraria/Dockerfile -t vereda-livraria-go:bench .
docker build -f reference/livraria/Dockerfile -t vereda-livraria-cake:bench .
$venv = Join-Path $env:LOCALAPPDATA 'Vereda/bench-python'
python -m venv $venv
$python = Join-Path $venv 'Scripts/python.exe'
& $python -m pip install psutil==7.1.3
& $python benchmark/pedidos.py --output "$venv/nova-medicao-pedidos.json"
```

Para ajustar a carga, use `--pares`, `--segundos-leitura` ou `--pedidos-escrita`.

## Deadlocks na criação concorrente de pedidos

No SQL Server 2025 Developer (17.0.5065.9), foram feitas 40 criações de pedido em cada combinação, em grupos de quatro requisições iniciadas juntas. Cada caso partiu de uma base fictícia nova com 40 livros, dois pedidos e dois itens. Go e CakePHP 5.4.5 receberam o mesmo pedido de dois itens usado no benchmark.

| Aplicação | `READ_COMMITTED_SNAPSHOT` | HTTP 201 | HTTP 500 | Deadlocks |
| --- | --- | ---: | ---: | ---: |
| Vereda em Go | `OFF` | 14 | 26 | 26 |
| CakePHP | `OFF` | 28 | 12 | 12 |
| Vereda em Go | `ON` | 40 | 0 | 0 |
| CakePHP | `ON` | 40 | 0 | 0 |

Os 38 grafos capturados pelo Extended Events com `OFF` identificaram a tabela `item_pedido` entre os recursos bloqueados. A leitura final do banco confirmou que só ficaram gravados os pedidos e itens das respostas `201`. Os resultados descrevem uma rodada por combinação nesse laboratório. [Dados da execução](resultado-concorrencia-pedidos.json)

Para repetir, use as imagens e o Python do benchmark acima. Execute o comando de preparação de uma base nova antes de cada combinação.

```powershell
foreach ($snapshot in 'OFF', 'ON') {
    foreach ($app in 'Go', 'CakePHP') {
        .\scripts\livraria-local.ps1 -Escrita -Livros 40
        & $python benchmark/concorrencia-pedidos.py --app $app --snapshot $snapshot --output "$venv/$app-$snapshot.json"
    }
}
```

## Livraria em SQL Server

### Resultado de 2 de dezembro de 2026

| Clientes simultâneos | Aplicação | p95 | Vazão | Memória do contêiner |
| ---: | --- | ---: | ---: | ---: |
| 1 | Vereda em Go | 28,04 ms | 96,39 req/s | 9,34 MiB |
| 1 | CakePHP | 48,58 ms | 40,90 req/s | 76,32 MiB |
| 4 | Vereda em Go | 28,71 ms | 270,59 req/s | 9,88 MiB |
| 4 | CakePHP | 48,13 ms | 146,98 req/s | 126,55 MiB |

As métricas são medianas de quatro rodadas em cada cenário. As duas versões devolveram JSON equivalente de 3.072 bytes e as 26.396 respostas cronometradas passaram na validação. A vazão do Go foi 2,36 vezes a do CakePHP com um cliente e 1,84 vez com quatro. O p95 foi 42,3% e 40,3% menor, respectivamente. A memória do CakePHP variou entre rodadas, com medianas de 99,57 a 151,95 MiB sob quatro clientes. Os resultados descrevem esta rota e estes servidores de teste. [Dados por rodada e eventos SQL](resultado-livraria.json)

Em cada nível de concorrência, o SQL Server registrou **três consultas de aplicação por requisição** nas duas versões. Foram a página de livros com editora, os autores em lote e a contagem total. Houve também três operações auxiliares do driver por pedido, registradas à parte.

O teste rodou em Windows 11 com Docker Engine 29.9.3 e WSL2, em um Core i7-1065G7 de quatro núcleos e oito processadores lógicos. O Docker tinha 2,84 GiB de RAM. Foram usados SQL Server 2025 Enterprise Developer CU11 (17.0.5065.9), Go 1.27.4, CakePHP 5.4.5 e PHP 8.2.36 com PDO_SQLSRV 5.12.0 e ODBC 18.7.2.1. O contêiner do CakePHP tinha cinco processos PHP, incluindo o processo principal.

### Carga e métricas

O ensaio usa `GET /livros?page=3&limit=20`, que traz 20 livros, uma editora para cada livro, a lista de autores e os metadados de paginação. As duas aplicações consultam a mesma base isolada de 20 mil livros, 20 editoras e 200 autores. O esquema, os índices e a ordem por ID de livros e autores são iguais. O ensaio cronometrado usa a lista sem filtro, e o comparador executado antes da medição também confere o filtro por editora.

O cliente Python compara o JSON dos dois servidores antes de cronometrar e confere cada resposta contra o corpo já verificado daquele servidor. Cada requisição abre uma conexão HTTP em loopback e lê o corpo inteiro. As aplicações rodam em contêineres Linux com limite de quatro CPUs cada. O PHP usa o servidor embutido de testes com múltiplos processos, OPcache e cache de metadados do CakePHP. O Go usa até quatro conexões SQL abertas e quatro ociosas. No PHP, o pool do unixODBC fica habilitado com `CPTimeout=120`. O script alterna a ordem em quatro pares de rodadas, de 12 segundos por aplicação, com um e quatro clientes simultâneos. O p95 é calculado por rodada, e a vazão é o total de respostas válidas dividido pelo tempo decorrido. [PHP com múltiplos workers](https://www.php.net/manual/en/features.commandline.webserver.php) · [Pool do ODBC no Linux](https://learn.microsoft.com/en-us/sql/connect/php/connection-pooling-microsoft-drivers-for-php-for-sql-server)

Para a contagem de SQL, Extended Events observa 20 chamadas por aplicação em cada nível de concorrência depois do aquecimento. Separa as consultas da página, dos autores e do total de livros dos eventos auxiliares do driver. A sessão é encerrada antes da cronometragem. A memória usada abaixo é a leitura amostrada de `docker stats` do contêiner da aplicação, incluindo os processos do PHP, medida em MiB. O contêiner do banco fica fora dessa métrica.

### Reproduzir a medição da livraria

Na raiz, com Go 1.26 ou superior, Docker Desktop, PowerShell e Python 3:

```powershell
.\scripts\livraria-local.ps1
docker build -f examples/livraria/Dockerfile -t vereda-livraria-go:bench .
docker build -f reference/livraria/Dockerfile -t vereda-livraria-cake:bench .
$venv = Join-Path $env:LOCALAPPDATA 'Vereda/bench-python'
python -m venv $venv
$python = Join-Path $venv 'Scripts/python.exe'
& $python -m pip install psutil==7.1.3
& $python benchmark/livraria.py --output "$venv/nova-medicao-livraria.json"
```

Execute o script na mesma sessão que preparou a base. Ele abre portas locais próprias (19091 e 19766) e encerra os contêineres das aplicações ao terminar. Os parâmetros `--pares` e `--segundos` ajustam a duração de cada cenário.

## CMS em SQL Server

## Com paginação, 1º de dezembro de 2026

A partir do passo 5, `GET /articles` devolve `{"articles": [...], "paging": {...}}` e faz duas consultas por pedido: a página e o `COUNT(*)`. A medição foi repetida com o mesmo método, a mesma máquina e a mesma massa de dados. O corpo JSON passou de 267 para 435 bytes nas duas aplicações. [Resultados por rodada e eventos SQL](resultado-paginado.json)

| Métrica | Vereda em Go | CakePHP |
| --- | ---: | ---: |
| Respostas válidas nas quatro rodadas | 8.078 | 1.583 |
| Erros HTTP ou divergências de corpo | 0 | 0 |
| Mediana dos p95 | 25,83 ms (antes 22,93) | 53,84 ms (antes 43,41) |
| Mediana das vazões | 135,51 req/s (antes 193,56) | 26,25 req/s (antes 37,06) |
| Memória residente, mediana das rodadas | 32,15 MiB | 34,59 MiB |
| Consultas por requisição auditada | página + `COUNT(*)` | página + `COUNT(*)` |

Neste cenário, a mediana dos p95 do Go foi 52,0% menor, com 5,16 vezes a vazão. A segunda consulta reduziu a vazão em cerca de 30% nas duas aplicações. O p95 subiu 2,9 ms no Go e 10,4 ms no CakePHP.

**Operações no SQL Server.** Em 20 pedidos, o Go executou a página com `sp_executesql` e o `COUNT(*)` como lote simples, sem parâmetros. O banco registrou também duas chamadas a `sp_reset_connection` por pedido, uma para cada consulta, porque cada uma tomou a conexão do pool. São quatro eventos por pedido. O CakePHP preparou e executou cada consulta com `sp_prepexec` e liberou cada uma com `sp_unprepare`. Também houve um `sp_reset_connection` por pedido. São cinco eventos por pedido. A comparação com o resultado anterior vale como ordem de grandeza: as duas medições usam o mesmo método, mas foram feitas em momentos diferentes.

## Sem paginação, 1º de dezembro de 2026

| Métrica | Vereda em Go | CakePHP |
| --- | ---: | ---: |
| Respostas válidas nas quatro rodadas | 11.758 | 2.214 |
| Erros HTTP ou divergências de corpo | 0 | 0 |
| Mediana dos p95 | 22,93 ms | 43,41 ms |
| Mediana das vazões | 193,56 req/s | 37,06 req/s |
| Memória residente, mediana das rodadas | 34,93 MiB | 34,75 MiB |
| Faixa das medianas de memória por rodada | 32,23–65,03 MiB | 34,02–37,18 MiB |
| SELECTs de listagem por requisição auditada | 1 | 1 |

Em quatro rodadas, o p95 do Go ficou entre 22,72 e 23,41 ms. O do CakePHP ficou entre 42,80 e 44,53 ms. A mediana dos p95 foi 47,2% menor para Go, com 5,22 vezes a vazão neste cenário serial. A primeira rodada do Go teve memória residente mais alta. Os maiores valores amostrados foram 65,32 MiB em Go e 37,20 MiB em PHP. A mediana de memória ao longo das rodadas foi próxima nas duas aplicações. [Resultados por rodada e eventos SQL](resultado.json)

**Operações no SQL Server.** Em 20 pedidos por aplicação, ambos executaram 20 consultas que trouxeram artigos e autores em um JOIN. Em Go, o banco registrou também 20 chamadas a `sp_reset_connection`. No CakePHP, o driver preparou e executou o SELECT com `sp_prepexec`; o banco registrou também 20 chamadas a `sp_reset_connection` e 20 a `sp_unprepare`. Isso corresponde a dois eventos de lote/RPC por pedido em Go e três em PHP. O ensaio não isolou o custo de cada operação.

**Ambiente.** Windows 11 Pro build 26300, Intel Core i7-1065G7 (4 núcleos, 8 processadores lógicos), 7,75 GiB de RAM visível ao Windows. Docker Engine 29.9.3 em WSL2, com 8 processadores lógicos e 2,84 GiB visíveis ao Docker. SQL Server 2025 Enterprise Developer CU11, build 17.0.5065.9, compatibilidade 170. Go 1.27.4 para Windows/amd64 e biblioteca HTTP padrão. CakePHP 5.4.5 no servidor embutido do PHP 8.2.23 com OPcache. Cliente Python 3.14.7 e psutil 7.1.3 na mesma máquina. A resposta JSON de cada aplicação teve 267 bytes. O resultado caracteriza esses servidores de desenvolvimento, com cache aquecido e um cliente local. Concorrência de produção, outros volumes e outras versões do SQL Server exigem medições próprias.

## Carga

Um cliente faz uma requisição por vez, lê a resposta inteira e inicia a próxima. O cenário mede a listagem completa dos três artigos fictícios e dois autores do [seed](../examples/cms/data/seed.sql). As duas aplicações leem o mesmo banco `vereda_cms` do SQL Server, com as mesmas chaves primárias, a restrição de unicidade do e-mail e o índice `ix_articles_user_id`. Ambas usam `INNER JOIN` e ordenação crescente pelo ID do artigo, sem filtro. Desde o passo 5, o pedido usa a primeira página padrão (20 itens), que contém os três artigos, e soma o `COUNT(*)`.

Antes de cronometrar, o [comparador](../scripts/comparar-artigos.py) valida o status 200, o tipo JSON, os campos, os valores e a ordem nas duas aplicações. Cada resposta posterior é comparada, byte a byte, à resposta já validada daquela aplicação. Um erro HTTP, falha de conexão ou corpo diferente interrompe o ensaio.

- **HTTP.** Loopback, HTTP/1.1 no cliente, `Connection: close`, sem compressão e sem pausas entre requisições. O relógio do cliente inclui a abertura da conexão TCP e a leitura integral do corpo. A concorrência 1 permite comparar o executável Go ao servidor de desenvolvimento do PHP no Windows.
- **Rodadas.** Cinco segundos de aquecimento por aplicação. Quatro pares de rodadas, com 15 segundos por aplicação em cada par. A ordem dos pares é Go/PHP, PHP/Go, Go/PHP e PHP/Go. Os dois processos permanecem vivos entre rodadas. O cliente usa um relógio monotônico e conclui a última requisição de cada janela.
- **Métricas.** Em cada rodada, o p95 é a amostra na posição `ceil(0,95 × N)` das latências ordenadas. A vazão é o total de respostas válidas dividido pelo tempo real. A cada aproximadamente 250 ms, o cliente lê o working set do processo servidor (RSS). O resumo usa a mediana dos quatro resultados por aplicação. A memória apresentada cobre o processo da aplicação, incluindo as páginas residentes do OPcache no caso do PHP. SQL Server, Docker, cliente de carga e outros processos ficam fora desse número.
- **Contagem de SQL.** Após o aquecimento e antes das rodadas, SQL Server Extended Events observa 20 requisições por aplicação. A sessão captura lotes e RPCs concluídos e identifica cada aplicação por um nome de conexão exclusivo. O arquivo de resultados registra os comandos observados e separa o SELECT da listagem de eventuais operações do driver. A sessão é removida antes da cronometragem.
- **Banco e runtimes.** Go usa `database/sql` com os padrões do pool (máximo de conexões abertas ilimitado e até duas ociosas) e `go-mssqldb` 1.12.0. A requisição serial precisa de uma conexão por vez. O CakePHP usa PDO_SQLSRV 5.12.0, pooling ODBC habilitado e cache de metadados aquecido. O PHP roda com OPcache ativo na CLI e debug desativado. O log de consultas do CakePHP está desligado durante o benchmark.

## Reproduzir no laboratório Windows

Use o SQL Server e o esqueleto CakePHP preparados no [guia do projeto](../README.md). A partir da raiz, execute no PowerShell 7:

```powershell
$base = 'vereda_teste_' + [guid]::NewGuid().ToString('N').Substring(0, 12)
.\scripts\sqlserver-local.ps1 -BancoTeste $base
$lab = Join-Path $env:LOCALAPPDATA 'Vereda'
$cake = Join-Path $lab 'cake-cms'
Copy-Item reference/cakephp/src/* "$cake/src" -Recurse -Force
Copy-Item reference/cakephp/config/*.php "$cake/config" -Force
Copy-Item reference/cakephp/templates/* "$cake/templates" -Recurse -Force
python -m venv "$lab/bench-python"
$python = "$lab/bench-python/Scripts/python.exe"
& $python -m pip install psutil==7.1.3
$dll = "$lab/php-drivers512/Windows/php_pdo_sqlsrv_82_ts_x64.dll"
& $python benchmark/medir.py --cake $cake --php D:/php/php8223/php.exe `
    --php-arg=-n --php-arg=-dextension_dir=D:/php/php8223/ext `
    --php-arg=-dzend_extension=opcache --php-arg=-dextension=intl `
    --php-arg=-dextension=mbstring --php-arg=-dextension=openssl `
    "--php-arg=-dextension=$dll" --output "$lab/nova-medicao.json"
```

Em outra instalação do PHP com as extensões já habilitadas no `php.ini`, passe o executável em `--php` e omita os argumentos de carregamento de extensões. O [script de medição](medir.py) compila o Go em um diretório temporário, inicia os dois processos em portas locais exclusivas (18082 e 18766) e os encerra ao terminar. O JSON da nova execução é gravado no caminho indicado por `--output`.

Para repetir o cenário por tag e autor, rode o mesmo comando com `--rota finders` e outro caminho em `--output`. Execute os cenários em sequência.
