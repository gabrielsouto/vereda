# Paridade com CakePHP

A referência de comportamento é **CakePHP 5.4.5**, fixado no [Composer da livraria](../reference/livraria/composer.lock). O inventário cobre os 24 namespaces do núcleo e os projetos oficiais destacados no guia. O CakePHP 4.4.17 entra quando um fluxo precisar reproduzir o comportamento dessa versão. [API 5.4](https://api.cakephp.org/5.4/namespace-Cake.html) · [Guia 5.x](https://book.cakephp.org/5.x/index.html) · [API 4.4](https://api.cakephp.org/4.4/namespace-Cake.html)

Cada entrega parte de um comportamento observável na aplicação. A verificação compara código de uso, resposta HTTP e estado do banco quando houver gravação. O inventário inicial é por componente. Os detalhes de cada API entram conforme viram casos de comparação.

Use o [roteiro de 38 entregas](roteiro-vereda.md) para acompanhar a ordem, os critérios de aceite e o estado dos itens em aberto.

A [lista de paridade da instalação padrão](paridade-instalacao-cakephp.md) amplia a comparação para o projeto limpo criado pelo Composer, incluindo o esqueleto, o núcleo e as ferramentas de desenvolvimento que ele instala.

## Aplicação web

| Componente do CakePHP | Cobertura no Vereda ou na biblioteca padrão | Comportamentos em aberto |
| --- | --- | --- |
| `Cake\Routing` | `http.ServeMux` despacha por método e caminho. [Geração por nome ou destino](#urls-das-edições-por-nome-e-destino) inclui base, host, extensão e restrições. [Escopos e prefixos](../web/scope.go) agrupam caminhos, nomes e middlewares. [Recursos REST](../web/resources.go) agrupam ações e recursos aninhados. A [tabela de rotas](../web/route_table.go) lista as rotas com nome e confere endereços. | Ampliar as convenções de rota conforme novos usos. |
| `Cake\Controller` | [Actions tipadas](../web/json.go), paginação, Flash e [componentes, callbacks, páginas genéricas e cache condicional](#componentes-e-revalidação-nas-páginas-do-jornal). | Ampliar os componentes conforme novos usos. |
| `Cake\Http` | `net/http` para requests e responses. [Negociação HTML/JSON](../web/negotiation.go), [formulários](../web/form.go), [Flash](../web/flash.go), [upload, sessão, CORS e cotas](#uploads-sessões-e-políticas-por-escopo) e [cliente HTTP configurável](#cliente-http-contra-um-servidor-local). | Ampliar os adaptadores conforme novos usos na aplicação. |
| `Cake\View` | [Templates com layout](../view/view.go), [Elements, Cells, blocos e temas](#elements-cells-blocos-e-temas), [links, ativos, breadcrumbs e formatos](#navegação-ativos-e-formatos), [FormHelper](../view/form.go), [links POST](../view/postlink.go), [paginador](../view/paginator.go) e Flash. | |
| `Cake\Error` | [Erros de domínio e panics correlacionados](#csp-https-e-erros-correlacionados) com renderização HTML ou JSON e registro no logger da aplicação, com o mesmo request_id dos [logs da requisição](#logs-correlacionados-por-requisição). | Expandir os renderizadores conforme novos usos. |
| `Cake\Network` | `net`, `net/tls` e `net/http` oferecem as operações básicas. O [cliente reutilizável](#cliente-http-contra-um-servidor-local) demonstra timeout, TLS, cancelamento e falhas de conexão. | |
| `Cake\Core` | [Configuração em camadas, bootstrap de plugins, eventos, serviços e retry](#configuração-bootstrap-e-plugins). A estrutura do CMS segue as convenções de controller e model. | |
| `Cake\Container` | [Registro tipado, aliases, fábricas, escopos e substituição](#localizador-de-tables-e-serviços-no-catálogo) e [bootstrap com plugins](#configuração-bootstrap-e-plugins). | |

As proteções atuais incluem verificação de origem, [CSRF](../web/csrf.go), [integridade do formulário de login](../web/form_protection.go) e hashing de senha em [`auth`](../auth/password.go). Políticas de cabeçalhos, CSP e redirecionamento para HTTPS continuam no inventário. [Segurança no CakePHP](https://book.cakephp.org/5.x/security.html)

## Dados e regras

| Componente do CakePHP | Cobertura no Vereda ou na biblioteca padrão | Comportamentos em aberto |
| --- | --- | --- |
| `Cake\Database` | `database/sql`, [parâmetros posicionais](../orm/positional.go), [dialetos de paginação](../orm/paginate.go), transações, [bloqueios em gravações de grafos](#leitura-e-gravação-do-grafo-de-pedido), chaves geradas e [SELECT com projeção tipada e expressões agrupadas](../orm/select.go). A livraria demonstra filtros, agregações, consultas compostas, tipos exatos, chaves compostas e lotes. SQLite, SQL Server e MySQL estão nos exemplos. | |
| `Cake\Datasource` | [`Queryer`, projeções e tabelas](../orm/table.go), [localização de repositórios](#localizador-de-tables-e-serviços-no-catálogo), [transformação de resultados tipados](#coleções-de-artigos) e [cache de consultas](#cache-do-catálogo-entre-processos). | |
| `Cake\ORM` | [Tables e persistência](../orm/table.go), structs de entidade, `Contain`, [associações diretas](../orm/direct_associations.go), [N:N, matching e junção](../orm/belongs_to_many.go), [Timestamp e CounterCache configuráveis](#timestamp-e-countercache-nas-notas-editoriais). A livraria cobre relações opcionais e autorreferentes e [grafos de associações](#leitura-e-gravação-do-grafo-de-pedido). O CMS demonstra finders, [eventos da Table](#eventos-na-publicação-de-artigos), [coleções](#coleções-de-artigos) e [Tree por escopo](#tree-avançado-no-cms). | |
| `Cake\Validation` | [Campos tipados, presença, nulos e erros por campo](../validation/validation.go). [Validação composta](#validação-composta-de-artigos) com conjuntos nomeados, condições, regras reutilizáveis e campos aninhados. CMS e livraria exercitam unicidade e referências. O Bake emite regras a partir do esquema. | Ampliar o catálogo de regras e mensagens conforme novos usos. |
| `Cake\Form` | [Formulário sem Table](#formulário-de-contato-sem-table) com esquema tipado, objetos aninhados e ação compartilhada por HTML e JSON. [`web.Form`](../web/form.go) atende formulários ligados a registros. | Cobrir outros controles e tipos de entrada conforme novos usos. |
| `Cake\Event` | [Listeners tipados, prioridade, propagação e eventos da aplicação e da Table](#eventos-na-publicação-de-artigos). | Eventos de outros ciclos de vida, previstos nas entregas que os utilizam. |
| `Cake\Collection` | `collection` opera sobre iteradores tipados, inclusive os de `Query.Iter` e `SelectQuery.Iter`. [Coleções no CMS](#coleções-de-artigos) | Expandir operações conforme surgirem casos de uso. |
| `Cake\Utility` | [Caminhos, árvores, inflexão, texto e arquivos](#utilitários-de-dados-texto-e-arquivos), [slugs](../text/slug.go) e pacotes padrão para arquivos, JSON, XML e segurança. | O pacote `nested` cobre caminhos literais e os curingas `{n}` e `{s}`. |
| `Cake\I18n` | [Catálogos por domínio](../i18n/catalog.go) com fallback, pluralização e `Plural` no estilo de `__dn()`, [arquivos .po e .pot](../i18n/po.go) carregados no catálogo e [extração do código Go](../i18n/extract.go). O [resumo editorial](#resumo-editorial-em-dois-idiomas) mostra datas, números, moeda e regras por idioma. | Extração de mensagens em templates. |

O CMS demonstra [Timestamp e CounterCache](#timestamp-e-countercache-nas-notas-editoriais), [Tree básico](#tree-básico-no-cms), [Tree avançado](#tree-avançado-no-cms) e [Translate](#translate-nos-artigos). [ORM do CakePHP](https://book.cakephp.org/5.x/orm.html)

## Operação e testes

| Componente do CakePHP | Cobertura no Vereda ou na biblioteca padrão | Comportamentos em aberto |
| --- | --- | --- |
| `Cake\Cache` | [Configurações nomeadas](../cache/cache.go) com prefixo, duração e grupos, backends [em memória e em arquivos](../cache/store.go), `Remember` e [cache de consultas do ORM](#cache-do-catálogo-entre-processos). | Backends Redis e Memcached. |
| `Cake\Lock` | [Locks nomeados](../lock/lock.go) com token, prazo, espera com limite, renovação e liberação só pelo titular, em memória e [numa tabela da base](../lock/engines.go). [Comparação entre processos](#locks-nomeados-entre-processos). | Backends Redis e Memcached. |
| `Cake\Log` | [Destinos por nível e canal](../logging/logging.go) sobre `log/slog`, request_id da requisição, [log de SQL](../orm/log.go), [arquivos](../logging/file.go) e máscara de credenciais. [Comparação de logs correlacionados](#logs-correlacionados-por-requisição). | Rotação de arquivos e destinos syslog ou console colorido. |
| `Cake\Mailer` | [Mensagens multipart](../mailer/message.go) com texto, HTML, anexos e imagens embutidas, [templates com layout](../mailer/mailer.go), perfis e [transportes SMTP, memória e debug](../mailer/transport.go), mais um [servidor SMTP de laboratório](../mailer/smtptest/server.go). [Comparação de entrega](#e-mail-com-templates-anexos-e-smtp-de-laboratório). | Autenticação além de PLAIN, DKIM e envio pela fila de jobs. |
| `Cake\Console` | [Registro de comandos e subcomandos, argumentos, opções, ajuda, completion, perguntas e encadeamento](#console-e-comandos-do-catálogo) com IO injetável e códigos de saída. O Bake usa o mesmo pacote. | |
| `Cake\Command` | Bake e seed entram como comandos nas aplicações. O pacote [`command`](../command/command.go) traz `routes list`, `routes check`, `cache list/clear/clear_all/clear_group`, `schema_cache build/clear` e `i18n extract`. [Comparação dos comandos de manutenção](#comandos-de-manutenção-rotas-cache-esquema-e-traduções). | Geração de URL pelo console (`routes generate`). |
| `Cake\TestSuite` | [Helpers HTTP, fixtures transacionais, captura de eventos, logs e e-mails](#suíte-de-integração-reutilizável), [comparação HTTP](../scripts/comparar-artigos.py) e testes de console com `Program.Execute` sobre buffers. | |

## Projetos oficiais do ecossistema

| Projeto | Situação no Vereda |
| --- | --- |
| Authentication | [Login e sessão](../web/auth.go), identificadores tipados e [composição de estratégias](#sessão-basic-e-escopo-de-autoria). O CMS combina sessão e HTTP Basic na API de acesso. |
| Authorization | [Política tipada de autoria](../examples/cms/policy/article.go) para decidir o acesso ao artigo e restringir a consulta antes de executá-la. |
| Bake | [Gera CRUD e associações](../bake/generate.go), [estrutura de aplicação e comandos de console](#bake-de-aplicações-e-comandos), com `vereda-bake.json` por projeto, templates locais e regeneração que preserva edições. |
| Chronos | `time` e [`calendar`](../calendar/calendar.go) cobrem fusos, início da semana e recorrência mensal com relógio injetável. O CakePHP da referência fixa `cakephp/chronos` 3.5.2. |
| Debug Kit | [Relatório por requisição com rota, duração, SQL e cache](#diagnóstico-por-requisição). |
| Elasticsearch | [Mapeamento, pesquisa, filtros e reindexação por alias](#pesquisa-e-reindexação-no-elasticsearch). |
| Migrations | [Runner reutilizável](../migrate/runner.go) com aplicação, status, histórico, rollback e encerramento de versão interrompida. [Construção de esquemas e introspecção](#construção-de-esquemas-e-evolução-de-migrations) comparadas com o plugin nos três bancos. |
| Phinx | O [pacote `schema`](../schema/schema.go) declara tabelas, colunas, índices e chaves e gera o DDL de cada dialeto, como o `Table` do Phinx usado pelo plugin. O runner também aceita comandos SQL declarados diretamente. |
| Queue | O pacote [`queue`](../queue/queue.go) enfileira jobs com atraso e limite de tentativas, e o worker reserva, executa, tenta de novo e registra falhas. Backends [em memória](../queue/memory.go) e [SQL](../queue/sql.go), e um [contrato de teste](../queue/queuetest/queuetest.go) para backends novos. [Comparação da fila](#fila-de-jobs-com-tentativas-e-workers-concorrentes). |

O guia lista individualmente os [projetos oficiais e seus manuais](https://book.cakephp.org/5.x/index.html).

## Primeiro caso entregue · Rotas com nome

O CMS registra a rota de artigo com o nome `articles:view`. A lista, a pesquisa por tags e a ficha da tag geram o destino usando esse nome e o slug. Alterar o padrão na configuração atualiza a ação de entrada e as URLs geradas.

**CakePHP**

```php
use Cake\Routing\Router;

$builder->get('/articles/{slug}', 'Articles::view', 'articles:view')->setPass(['slug']);
Router::url(['_name' => 'articles:view', 'slug' => $article->slug]);
```

**Vereda**

```go
named := web.NewRouter(mux)
named.Handle("articles:view", "GET /articles/{slug}", handler)
target, err := named.URL("articles:view", map[string]string{"slug": article.Slug}, nil)
```

O roteador gera caminhos locais e escapa parâmetros de um segmento e a query string. O ServeMux continua responsável por reconhecer o método e entregar o parâmetro à action. [Rotas com nome no CakePHP](https://book.cakephp.org/5.x/development/routing.html#using-named-routes) · [Rotas no CMS Go](../examples/cms/routes.go) · [Rotas na referência](../reference/cakephp/config/routes.php)

O teste Go altera o prefixo da rota e segue a URL resultante até a action. O comparador em `--html` confere os três destinos na ficha da tag e abre o artigo. [Teste do roteador](../web/router_test.go) · [Comparador HTTP](../scripts/comparar-artigos.py)

## Timestamp nos artigos

A configuração fica na Table. No CakePHP, a [ArticlesTable](../reference/cakephp/src/Model/Table/ArticlesTable.php) ativa `$this->addBehavior('Timestamp')`. Na [Table do CMS em Go](../examples/cms/model/table/articles.go), a opção é `Timestamp: &orm.Timestamp{}`. [Comportamento padrão do Timestamp no CakePHP](https://book.cakephp.org/5.x/orm/behaviors/timestamp.html)

O mesmo relógio fornece `created` e `modified` no `INSERT`. Na edição, a Table preserva `created` e atualiza `modified`. Se a edição muda só as tags, o CMS passa a coluna `modified` à atualização do artigo na mesma transação que grava os vínculos. Uma edição sem alterações preserva as datas.

O CMS usa UTC com precisão de segundos. A migração 005 adiciona as colunas em SQLite, SQL Server e MySQL. Artigos anteriores podem ter `NULL` para datas cujo histórico é desconhecido. A Table Go lê os dois valores como `*time.Time`. Os campos de auditoria ficam internos ao modelo nas duas implementações.

O [teste SQLite](../examples/cms/timestamp_test.go) controla o relógio. O [comparador HTTP](../scripts/comparar-artigos.py) lê as datas na base fictícia e força uma falha no vínculo com tags depois da tentativa de gravar o artigo. Ele confere que o rollback preserva as datas, o título e as tags anteriores e que uma criação revertida fica fora do banco.

Com as duas aplicações na mesma base criada com `-BancoTeste`, execute `python scripts/comparar-artigos.py --timestamp --base-teste $base`. Para MySQL, acrescente `--banco mysql`.

## Finders por tag e autor

A [Table de artigos](../examples/cms/model/table/articles.go) declara os filtros reutilizáveis. No CakePHP, os métodos `findTagged` e `findOwnedBy` recebem uma consulta. No Go, os métodos retornam um `orm.Finder[entity.Article]` que transforma a consulta tipada. A aplicação decide quais finders aplicar antes de carregar `Users` e paginar. [Finders personalizados no CakePHP](https://book.cakephp.org/5.x/orm/retrieving-data-and-resultsets.html#custom-finder-methods)

```php
$query = $this->Articles->find('tagged', tags: ['go'])
    ->find('ownedBy', email: 'lia@example.org')
    ->contain(['Users'])
    ->orderBy(['Articles.id' => 'ASC']);
$page = $this->paginate($query);
```

```go
page, err := articles.Find().
    With(articles.Tagged("go"), articles.OwnedBy("lia@example.org")).
    Contain(articles.Users).OrderByID().Paginate(ctx, settings.Request(query))
```

`GET /articles?tag=go&author=lia%40example.org&limit=1` exercita os dois filtros. `tag=` seleciona artigos sem tags. Execute `python scripts/comparar-artigos.py --finders --html` para conferir registros, autores, contagem e o link da página seguinte.

## Validação e regras dos artigos

`FieldRules[string]` corresponde à declaração de `validationDefault()` da Table. O título é obrigatório na criação. Na edição, um campo omitido preserva o título. Valor nulo, vazio, de tipo incorreto ou fora dos limites produz o erro de campo correspondente.

Na gravação, `ExistsIn` e `Unique` são regras da Table equivalentes às do `buildRules()` do CakePHP. `Unique` pode excluir o ID do registro editado. A transação usa os mesmos erros de referência e unicidade que o controller já publica. As restrições SQL continuam protegendo a integridade do banco.

A livraria reaproveita `ExistsIn` nos cadastros com chave estrangeira. No CMS, `python scripts/comparar-artigos.py --formulario --escrita --crud --base-teste $base` compara as respostas e efeitos de criação e edição.

## Gravação de registros relacionados

`orm.SaveGraph` executa a gravação principal, as associações e `AfterSave` na mesma transação. `AfterCommit` recebe o resultado somente após o commit. Um erro em qualquer etapa transacional reverte o conjunto. Para garantir essa ordem, a API exige uma conexão que permita ao ORM iniciar e confirmar a transação.

O [cadastro da livraria](../examples/livraria/cadastro/escrita.go) usa as etapas para salvar livro e autores ou pedido e itens. O [teste SQLite](../examples/cms/save_graph_test.go) exercita um artigo com tag, recusa a gravação em `AfterSave` e verifica a visibilidade do vínculo em `AfterCommit`.

No CMS, `SaveGraph` inclui `Timestamp`, gravação de tags e atualização de `users.article_count`. No CakePHP, a Table declara `addBehavior('CounterCache', ['Users' => ['article_count']])`. No Go, a Table chama `orm.CounterCache.Refresh` na mesma transação quando um artigo é criado, transferido ou excluído. O comparador `--timestamp` verifica datas, vínculos e contador. [Caso de rollback do contador em SQLite](../examples/cms/counter_cache_test.go)

## Migrations e Bake

O [runner do Vereda](../migrate/runner.go) aplica versões pendentes em ordem, mostra o histórico e reverte a última versão. SQLite e SQL Server usam uma transação para o esquema e o histórico. No MySQL, DDL pode confirmar implicitamente. O runner mantém o bloqueio durante a execução e marca no histórico qualquer versão interrompida para que o estado parcial seja inspecionado antes do próximo comando.

O exemplo de notas cria uma tabela com título único e adiciona uma descrição opcional. As versões 3 e 4 do CMS usam a [API de esquemas](#construção-de-esquemas-e-evolução-de-migrations). No CakePHP, `bin/cake migrations migrate`, `status` e `rollback` usam as [migrações equivalentes](../reference/cakephp/config/Migrations). No Vereda, em uma cópia do CMS, rode os comandos abaixo com um novo arquivo SQLite:

```powershell
go -C examples/cms run ./cmd/migrate up --sqlite notas.sqlite
go -C examples/cms run ./cmd/migrate status --sqlite notas.sqlite
go -C examples/cms run ./cmd/bake all notes --sqlite notas.sqlite
go -C examples/cms run ./cmd/migrate down --sqlite notas.sqlite
```

O Bake gera rotas, controller, Table, entidade, formulários e um teste HTTP. A Table usa `FieldRules`, os verificadores de persistência e `SaveGraph`. Para exercitar o CRUD no teste gerado do CMS, aplique `migrations.Notes` ao banco SQLite de `demoDB` antes de configurar as rotas. Para SQL Server e MySQL, configure a conexão da base vazia e os privilégios de DDL para o comando de migração.

## Sessão, políticas e formulários

No CakePHP, Authentication resolve a identidade da sessão e Authorization consulta a política do artigo. No CMS em Go, `Auth` usa `Session[int64]` e resolve o usuário. Uma `web.Policy[User, Article]` usa essa identidade para decidir se o artigo pode ser editado ou excluído.

`web.CSRF` verifica o token dos formulários e o cookie assinado. `web.FormProtection` verifica separadamente a ação, os campos esperados e os valores fixos configurados. O CMS usa a segunda proteção no login, em paralelo com o `FormProtectionComponent` da referência. Os helpers `csrfField` e `formToken` renderizam os campos ocultos. [Proteção de formulários no CakePHP](https://book.cakephp.org/5.x/controllers/components/form-protection.html)

O comparador `--auth --formulario --crud` verifica redirecionamentos, login, logout, política de autoria e a recusa de tokens ausentes, inválidos e de campos adulterados. O [teste de integridade](../web/form_protection_test.go) cobre também alteração da ação e de valores fixos.

## Query Builder no relatório por editora

`GET /relatorios/livros-por-editora?ano=2002` devolve a contagem de livros de cada editora em ordem de ID. O filtro por ano fica no `ON` do `LEFT JOIN`. Assim, editoras sem livros naquele ano continuam no resultado, e `COUNT(livro.id)` devolve zero para elas. Omitir `ano` retorna o total de todos os anos. Um valor inválido recebe HTTP 422.

**CakePHP**

```php
$query = $this->find();
$query->select(['Editoras.id', 'Editoras.nome', 'total_livros' => $query->func()->count('Livros.id')])
    ->leftJoinWith('Livros', fn (SelectQuery $livros) => $livros->where(['Livros.ano_publicacao' => $ano]))
    ->groupBy(['Editoras.id', 'Editoras.nome'])
    ->orderByAsc('Editoras.id');
```

**Vereda**

```go
id, nome, livro := orm.Col("editora.id"), orm.Col("editora.nome"), orm.Col("livro.id")
on := orm.And(
    orm.Eq(orm.Col("livro.editora_id"), id),
    orm.Eq(orm.Col("livro.ano_publicacao"), orm.Value(ano)),
)
return orm.Select(db, "editora", func(row *ResumoEditora) []any {
    return []any{&row.ID, &row.Nome, &row.TotalLivros}
}, id, nome, orm.Count(livro).As("total_livros")).
    LeftJoin("livro", on).GroupBy(id, nome).OrderBy(id, false).All(ctx)
```

Em Go, `Col` valida o identificador e `Value` cria um parâmetro do driver. A projeção lê o resultado em `ResumoEditora`. O teste HTTP em SQLite confere os totais e uma consulta por requisição bem-sucedida. O comparador `--relatorios` valida o JSON com e sem ano, ano sem resultados e entradas inválidas. [Table em Go](../examples/livraria/model/table/editoras.go) · [Table em CakePHP](../reference/livraria/src/Model/Table/EditorasTable.php) · [Query Builder no CakePHP](https://book.cakephp.org/5.x/orm/query-builder.html#using-sql-functions)

## Escopos e prefixos no CMS

O índice público oferece o link **Meus artigos** ao usuário logado. `/admin` redireciona ao índice `/admin/articles`. O painel lista os artigos do usuário. O detalhe administrativo devolve HTTP 403 ao acessar um artigo de outro autor. As actions ficam em `controller/admin` no Go e em `Controller/Admin` no CakePHP.

**CakePHP**

```php
$routes->prefix('Admin', ['_namePrefix' => 'admin:'], function (RouteBuilder $admin): void {
    $admin->scope('/articles', ['_namePrefix' => 'articles:'], function (RouteBuilder $articles): void {
        $articles->get('/{slug}', 'Articles::view', 'view')->setPass(['slug']);
    });
});
```

**Vereda**

```go
admin := router.Prefix("Admin").With(auth.Require)
articles := admin.Scope("/articles", "articles:")
articles.Handle("view", "GET /{slug}", detail)
target, err := articles.URL("view", map[string]string{"slug": slug}, nil)
```

`Prefix("Admin")` acrescenta `/admin` ao caminho e `admin:` ao nome. O escopo aninhado forma `admin:articles:view` e herda o middleware de login. O layout da referência usa `prefix => false` nos links de login e logout, que apontam para o controller público. O comparador `--rotas --base-teste $base` verifica os redirecionamentos, segue os links nomeados das páginas e compara a lista e o detalhe em JSON. [Rotas no Go](../examples/cms/routes.go) · [Rotas no CakePHP](../reference/cakephp/config/routes.php) · [Prefixos no CakePHP](https://book.cakephp.org/5.x/development/routing.html#prefix-routing)

## Tree básico no CMS

As categorias têm `id`, `parent_id`, `lft` e `rght`. O CMS lista em ordem de árvore com `GET /categories`, devolve o caminho completo em `GET /categories/{id}/path` e os descendentes em `GET /categories/{id}/descendants`. A criação envia JSON com `name` e `parent_id` para `POST /categories`. A movimentação envia `id` e `parent_id` para `POST /categories/move`. Ambas as escritas exigem login. Um pai nulo indica uma raiz.

No CakePHP, a Table declara `addBehavior('Tree')`. Criar ou mover o nó altera `parent_id` e salva a entidade, dentro da transação que protege a árvore. A leitura por ramo usa `find('path', for: $id)` e `find('children', for: $id)`. O Go declara `orm.Tree[string]` com a projeção do nome e usa os métodos abaixo. [Table em CakePHP](../reference/cakephp/src/Model/Table/CategoriesTable.php) · [Tree no CakePHP](https://book.cakephp.org/5.x/orm/behaviors/tree.html)

```go
id, err := tree.Create(ctx, &pai, orm.Column{Name: "name", Value: "Romances"})
err = tree.Move(ctx, id, &novoPai)
caminho, err := tree.Path(ctx, id)
descendentes, err := tree.Descendants(ctx, id)
```

Go e CakePHP adquirem a mesma linha de bloqueio antes de alterar categorias. O Vereda recalcula os intervalos a partir da ordem dos irmãos e grava somente os limites que mudaram. A transação inclui a alteração do pai e as escritas de posição. [Implementação no Vereda](../orm/tree.go) · [Controller Go](../examples/cms/controller/categories.go)

Prepare uma base nova com `-BancoTeste`, inicie os dois servidores contra essa base e execute `python scripts/comparar-artigos.py --tree --base-teste $base` nas portas configuradas. Acrescente `--banco mysql` para MySQL. O comparador cria e remove categorias fictícias em cada versão, verifica a ordem, os caminhos, os descendentes e força um erro de banco durante o movimento. Depois compara no SQL os pais e os limites de cada nó. [Teste SQLite](../examples/cms/tree_test.go) · [Comparador HTTP](../scripts/comparar-artigos.py)

A regressão de fechamento passou com CakePHP 5.4.5 no SQL Server 2025 e no MySQL 8.4.13. Ela repetiu a criação, a leitura, o movimento de ramo, a rejeição de ciclos e o rollback com inspeção do estado do banco.

## Rotas de recursos no CMS

`GET /api/articles` lista artigos e devolve links HTTP para o índice e o primeiro item da página. Esses links usam os nomes `api:articles:index` e `api:articles:view`. O detalhe `GET /api/articles/10/tags/2` devolve a tag 2 do artigo 10. O recurso de tags oferece somente detalhe dentro desse escopo.

```go
api := router.Scope("/api", "api:")
articles := api.Resources("articles", "id", web.ResourceActions{Index: index, View: view})
articles.Member("article_id").Resources("tags", "id", web.ResourceActions{View: tagView})
```

```php
$api->resources('Articles', ['only' => ['index', 'view']], function (RouteBuilder $article): void {
    $article->resources('Tags', ['only' => ['view']]);
});
```

O nome de um recurso inclui o escopo e a ação. No CakePHP da referência, `connectOptions` configura os nomes explícitos usados para gerar os mesmos links. O Go registra apenas os handlers fornecidos e delega ao `ServeMux` a resposta para métodos indisponíveis. A referência declara a resposta `OPTIONS` do detalhe que o comparador exercita. [Configuração Go](../examples/cms/routes_resources.go) · [Configuração CakePHP](../reference/cakephp/config/routes.php) · [Rotas de recursos no CakePHP](https://book.cakephp.org/5.x/development/routing.html#resource-routing)

O comparador `--recursos` confere a lista, abre o detalhe pelo link gerado, consulta a tag com dois IDs e verifica 404 para o índice aninhado omitido e 405 para o método indisponível. [Teste com SQLite](../examples/cms/resources_test.go) · [Comparador HTTP](../scripts/comparar-artigos.py)

A regressão de fechamento passou com CakePHP 5.4.5 nos dois bancos com `.\scripts\validar-cms.ps1 -Comparar '--tree','--recursos','--detalhe'`.

## Translate nos artigos

`GET /article-translations/primeira-pauta?locale=fr&include=es` devolve o título em francês quando presente, usa o inglês como fallback e, em seguida, o título original em português. O mapa `translations` contém apenas os idiomas pedidos em `include`. O CMS configura os idiomas `pt` e `en` como original e fallback.

Em Go, a Table fornece `orm.Translate[ArticleTranslation]` com a projeção dos campos traduzíveis. O controller carrega os idiomas necessários em uma consulta à tabela de traduções e resolve o título sobre o original.

```go
translations := articles.Translations()
localized, err := translations.Load(ctx, article.ID, "fr", "en", "es")
if err != nil {
    return err
}
result, err := translations.Resolve(table.ArticleTranslation{Title: &article.Title}, localized, "fr")
```

No CakePHP, a Table registra o behavior `Translate` com estratégia `ShadowTable`. A ação carrega os registros com o finder `translations` e aplica a mesma ordem de fallback.

```php
$article = $table->find('translations', locales: ['fr', 'en', 'es'])
    ->where(['LocalizedArticles.slug' => $slug])->firstOrFail();
$translations = $article->get('_translations');
$title = $translations['fr']->title ?? $translations['en']->title ?? $article->title;
```

O autor pode enviar `POST /article-translations` com `{"slug":"primeira-pauta","translations":{"es":{"title":"Primera tarea"}}}`. A tabela `articles_translations` usa a chave `(id, locale)`. As duas aplicações serializam gravações do mesmo artigo pela linha principal e salvam os idiomas informados numa transação. No Go, `Save` recebe um mapa de idiomas para colunas. Na referência, cada gravação usa o locale do behavior dentro da transação. [Table Go](../examples/cms/model/table/translations.go) · [Table CakePHP](../reference/cakephp/src/Model/Table/LocalizedArticlesTable.php) · [Translate no CakePHP](https://book.cakephp.org/5.x/orm/behaviors/translate.html)

`go -C examples/cms test -run TestTraducoesDeArtigo -count=1 ./...` passa com SQLite em memória. O teste HTTP cobre a seleção de idioma, fallback, edição isolada, autorização e rollback. Em bases fictícias novas, `python scripts/comparar-artigos.py --translate --recursos --detalhe --banco <dialeto> --base-teste <base> --go <porta> --cake <porta>` passou no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13 com CakePHP 5.4.5. O comparador provocou erro na segunda gravação e conferiu a reversão pelo HTTP e pelo estado físico das traduções. [Teste SQLite](../examples/cms/translations_test.go) · [Comparador HTTP](../scripts/comparar-artigos.py)

## Expressões SQL no relatório de preços

`GET /relatorios/precos-por-editora` devolve soma, média, mínimo e máximo de preço por editora em uma consulta. O `LEFT JOIN` mantém as editoras sem correspondências, com quatro estatísticas nulas. Os filtros `titulo` e `padrao` são alternativas no `JOIN`. O filtro `teto` usa `HAVING` para limitar a média e inclui as editoras cuja média é nula.

```go
media := orm.Avg(orm.CastDecimal(orm.Col("livro.preco"), 18, 2))
query = query.Where(orm.In(orm.Col("editora.id"), orm.Values(ids...)...)).
    Having(orm.Or(orm.IsNull(media), orm.Not(orm.Gt(media, orm.Value(teto)))))
```

```php
$media = $query->func()->avg($query->func()->cast('Livros.preco', 'DECIMAL(18,2)'));
$query->where($ids ? $query->expr()->in('Editoras.id', $ids, 'integer') : $query->expr('1 = 0'));
$query->having($query->expr()->or([])->isNull(clone $media)
    ->not($query->expr()->gt(clone $media, $teto, 'integer')));
```

`Value` e `Values` entregam os valores Go ao driver com seus tipos. A lista vazia em `In` compila como `1 = 0` sem consumir um parâmetro. No relatório, `titulo` usa igualdade para preservar o significado literal de apóstrofo, `_` e `%`. Somente `padrao` usa os curingas de `LIKE`. O `CAST` mantém ordem numérica mesmo na fixture SQLite, que armazena o preço como texto. O relatório apresenta números JSON com até duas casas. [Expressões Go](../orm/select_expressions.go) · [Table Go](../examples/livraria/model/table/editoras.go) · [Table CakePHP](../reference/livraria/src/Model/Table/EditorasTable.php) · [Query Builder do CakePHP](https://book.cakephp.org/5.x/orm/query-builder.html)

`go test -count=1 ./orm` conferiu o SQL e a ordem dos valores nomeados e posicionais. `go -C examples/livraria test -run TestRelatorioPrecosPorEditora -count=1 ./...` conferiu uma consulta por resposta válida, agregações nulas, título literal presente na fixture, lista vazia e teto. `.\scripts\validar-livraria.ps1 -Livros 40` comparou o relatório com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13, com sete combinações de filtros e cinco entradas inválidas. A suíte também verificou os cadastros e relações existentes. [Teste SQL](../orm/select_test.go) · [Teste HTTP](../examples/livraria/relatorios_test.go) · [Comparador](../scripts/comparar-livraria.py)

## Consultas compostas no relatório de movimentos

`GET /relatorios/movimentos-por-cliente` agrupa pedidos e devoluções por cliente. Um pedido com duas devoluções gera três movimentos com `UNION ALL` e um movimento com `UNION` (`unicos=1`). A subconsulta escalar soma as unidades devolvidas mesmo no modo único. O `EXISTS` filtra o grupo pelo nome do cliente e `HAVING` aplica o total mínimo de movimentos.

```go
movimentos := pedidos.UnionAll(devolucoes)
q := orm.SelectFrom(db, movimentos, "mov", destinos, grupo.As("cliente_id"),
    total.As("movimentos"), orm.Scalar(unidades).As("unidades_devolvidas"))
pagina, err := q.Where(orm.Exists(clientes)).GroupBy(grupo).
    Having(orm.Gte(total, orm.Value(minimo))).OrderBy(grupo, false).
    Paginate(ctx, dialect, req)
```

```php
$pedidos->unionAll($devolucoes);
$query = $table->find()->from(['mov' => $pedidos], true)
    ->select(['cliente_id' => 'mov.cliente_id', 'movimentos' => $total, 'unidades_devolvidas' => $unidades]);
$query->where($query->expr()->exists($clientes))->groupBy('mov.cliente_id')
    ->having($query->expr()->gte(clone $total, $minimo, 'integer'))->orderByAsc('mov.cliente_id');
$pagina = (new NumericPaginator())->paginate($query, $params, ['limit' => 20, 'maxLimit' => 100]);
```

O compilador atribui nomes de parâmetros na sequência do SQL completo, inclusive ao reutilizar uma subconsulta. O `Paginate` usa a ordenação declarada para buscar a página e conta as linhas de outra versão da consulta que preserva os filtros, `GROUP BY`, `HAVING`, `DISTINCT` e uniões. Nomeie com aliases únicos as projeções que forem usadas como tabelas derivadas. A ordenação fica no `SELECT` externo, compatível com os três dialetos. [Consultas compostas Go](../orm/select_compound.go) · [Table Go](../examples/livraria/model/table/movimentos.go) · [Table CakePHP](../reference/livraria/src/Model/Table/PedidosTable.php) · [Query Builder do CakePHP](https://book.cakephp.org/5.x/orm/query-builder.html#more-complex-queries)

`go test -run TestSelectComposto -count=1 ./orm` verificou a ordem dos parâmetros nomeados e posicionais, uniões aninhadas e erros de composição. `go -C examples/livraria test -run TestRelatorioMovimentosPorCliente -count=1 ./...` conferiu `DISTINCT` no SQLite e confirmou duas consultas por página válida, incluindo a contagem. `.\scripts\validar-livraria.ps1 -Livros 40` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. A comparação conferiu oito respostas completas, duas páginas fora do intervalo e quatro filtros inválidos. [Teste SQL](../orm/select_compound_test.go) · [Teste em SQLite](../examples/livraria/relatorios_test.go) · [Comparador](../scripts/comparar-livraria.py)

## Tipos, chaves compostas e lotes de tarifas

`GET /tarifas/1/2025-01-02` usa a chave `(editora_id, vigente_em)` e devolve `99999999999999.1234` como texto decimal, a data civil `2025-01-02`, um booleano e uma observação anulável. A editora 2 tem uma tarifa na mesma data, com valores próprios. `PUT` altera somente a observação da linha identificada pelos dois valores da chave.

```go
// A Table declara KeyColumns: []string{"editora_id", "vigente_em"}.
key := orm.Key{editoraID, data}
tarifa, err := tarifas.Find().OneByKey(ctx, key)
// Depois de tratar o erro, a mesma chave identifica a linha a atualizar.
alteradas, err := tarifas.UpdateByKey(ctx, key, orm.Column{Name: "observacao", Value: texto})
```

```php
// initialize() chama setPrimaryKey(['editora_id', 'vigente_em']).
$tarifa = $tarifas->get([$editoraId, $data]);
$tarifa->set('observacao', $texto);
$tarifas->saveOrFail($tarifa);
```

`Decimal` implementa `sql.Scanner` e `driver.Valuer` com dígitos exatos. `ParseDecimal` valida a precisão e completa a escala pedida. `Date` usa `YYYY-MM-DD` e preserva a data civil que vem do driver. `database/sql` converte os booleanos da projeção, e `*string` distingue `NULL` de `""`. No exemplo, SQL Server e MySQL armazenam `DECIMAL(18,4)` e `DATE`. A fixture SQLite guarda os dígitos em `TEXT` para conservar a escala e a precisão. [Tipos Go](../orm/types.go) · [Tipos do CakePHP](https://book.cakephp.org/5.x/orm/database-basics.html#data-types)

`POST /tarifas/lote` aplica `UpdateAll`, `DeleteAll` e `InsertMany` na mesma transação. A resposta informa quantas linhas foram afetadas por operação. As contagens seguem o driver. A referência usa `transactional`, `updateAll`, `deleteAll` e `insertQuery` com várias linhas. O Go limita cada `INSERT` a 999 parâmetros e abre uma transação própria quando precisa dividi-lo em vários comandos. Nesse caso, use uma conexão capaz de iniciar a transação. [Table Go](../examples/livraria/model/table/tarifas.go) · [Table CakePHP](../reference/livraria/src/Model/Table/TarifasTable.php) · [Gravação no CakePHP](https://book.cakephp.org/5.x/orm/saving-data.html#bulk-updates)

`.\scripts\validar-livraria.ps1 -Livros 40` passou com CakePHP 5.4.5 em SQL Server 2025 (17.0.5065.9) e MySQL 8.4.13. Cada aplicação editou uma observação e a outra conferiu as duas editoras na mesma data. O lote válido reportou duas atualizações, uma exclusão e duas inserções. O comparador leu as linhas diretamente em cada banco para confirmar o rollback por colisão de chave e a restauração da fixture. No SQLite, `TestInsertManyReverteComandosAnterioresDoLote` provoca uma colisão no segundo `INSERT` e confirma que o primeiro foi revertido. [Testes de tipos](../orm/types_test.go) · [Testes de tarifas](../examples/livraria/tarifas_test.go) · [Comparador](../scripts/comparar-livraria.py)

## Leitura e gravação do grafo de pedido

`GET /pedidos/1/grafo?estrategia=subquery&minimo=2&notas_de=3` devolve o pedido, os itens com quantidade de pelo menos dois e as notas escritas pelo funcionário 3. As duas estratégias carregam os itens e as notas separadamente da raiz. `select` carrega em lotes com os IDs retornados e `subquery` usa a seleção das chaves do nível anterior. A projeção da aplicação conserva as chaves necessárias para encaixar os filhos na struct correta.

```go
itens.Strategy = orm.AssociationSubquery
itens = itens.With(func(q orm.Query[ItemGrafo]) orm.Query[ItemGrafo] {
    return q.Where(orm.Condition{SQL: "{this}.quantidade >= ?", Args: []any{minimo}})
})
pedido, err := pedidos.Find().Contain(itens).OneByKey(ctx, orm.Key{id})
```

```php
$pedido = $this->find()->select(['Pedidos.id', 'Pedidos.funcionario_id'])
    ->contain(['Itens' => [
        'strategy' => 'subquery',
        'queryBuilder' => fn (SelectQuery $q) => $q->where(['Itens.quantidade >=' => $minimo]),
        'Notas' => ['strategy' => 'subquery'],
    ]])->where(['Pedidos.id' => $id])->firstOrFail();
```

`PUT /pedidos/{id}/grafo` usa `SaveGraph` para bloquear a raiz, gravar o responsável e reconciliar os itens pelo `livro_id`. `ReplaceCollection` recebe a conexão da transação. A slice `nil` preserva a coleção e uma slice vazia a limpa. A aplicação usa a mesma regra para as notas de cada item. No CakePHP, as coleções presentes ficam marcadas como alteradas e `saveOrFail` recebe `associated => ['Itens.Notas']` dentro de `transactional`. As duas implementações bloqueiam a mesma linha do pedido antes de carregar os filhos. [Table Go](../examples/livraria/model/table/pedido_grafo.go) · [Table CakePHP](../reference/livraria/src/Model/Table/PedidosTable.php) · [Carregamento no CakePHP](https://book.cakephp.org/5.x/orm/retrieving-data-and-resultsets.html#passing-conditions-to-contain) · [Gravação no CakePHP](https://book.cakephp.org/5.x/orm/saving-data.html#saving-associations)

O teste SQLite conferiu as mesmas structs e três consultas para cada estratégia, além da janela de associação na segunda página. Também testou omissão, limpeza e restauração após erro de chave estrangeira. `.\scripts\validar-livraria.ps1 -Livros 40` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. Em cada motor, a comparação leu o estado físico do pedido, dos itens e das notas após a falha na última nota. O teste concorrente disparou duas escritas incompatíveis, uma em cada aplicação, e conferiu que ambas responderam com sua edição completa e o estado final correspondeu a uma delas. [Testes SQLite](../examples/livraria/pedido_grafo_test.go) · [Comparador](../scripts/comparar-livraria.py)

## Tree avançado no CMS

`/categories` opera no catálogo principal. `/archive/categories` opera na mesma tabela com `tree_key` diferente. A migração 009 atribui `main` às categorias existentes e cria a linha de bloqueio do arquivo. O `TreeScope` do Go explicita a coluna, o valor e a chave de bloqueio. A referência CakePHP usa o `scope` do behavior `Tree` e uma Table para cada catálogo. As leituras por ID e as gravações respeitam o escopo, inclusive ao localizar o pai.

```go
tree.Scope = orm.TreeScope{Column: "tree_key", Value: "archive", LockName: "categories:archive"}
err := tree.Reorder(ctx, categoryID, -1)
```

```php
$this->addBehavior('Tree', ['scope' => ['tree_key' => 'archive']]);
$this->getBehavior('Tree')->moveUp($node, 1);
```

Em cada catálogo, `GET /verify` no caminho da coleção devolve `{"valid":true}` quando os limites e `parent_id` descrevem a mesma estrutura. As escritas abaixo usam JSON e a sessão do CMS.

| Caminho após `/categories` ou `/archive/categories` | Corpo e efeito |
| --- | --- |
| `POST /reorder` | `{"id":3,"steps":-1}` sobe uma posição entre irmãos. Passos positivos descem. |
| `POST /remove` | `{"id":3}` promove os filhos no lugar do nó. Com `"branch":true`, remove todo o ramo. |
| `POST /recover` | `{}` recompõe `lft` e `rght` a partir dos pais e ordena irmãos por ID. Relações de pai inválidas devem ser corrigidas antes. |

O verificador do Go compara os limites gravados com os calculados a partir da hierarquia. A referência implementa uma verificação da sequência dos limites e usa `recover()` para regravá-los. A remoção reaproveita `removeFromTree()` no CakePHP e apaga ramos de baixo para cima para respeitar a FK autorreferente. As alterações do mesmo catálogo disputam a mesma linha de bloqueio dentro da transação. [Tree Go](../orm/tree_operations.go) · [Table CakePHP](../reference/cakephp/src/Model/Table/CategoriesTable.php) · [Tree do CakePHP](https://book.cakephp.org/5.x/orm/behaviors/tree.html)

`go -C examples/cms test -run TestTree -count=1 ./...` passou no SQLite em memória. Em bases novas, `python scripts/comparar-artigos.py --tree --tree-advanced --detalhe --banco <dialeto> --base-teste <base> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. Os casos verificaram reordenação nos dois sentidos, promoção, exclusão de um ramo com três níveis, recuperação de limites, rejeição de pai cruzado e duas reordenações concorrentes em Go e CakePHP. O comparador também conferiu no banco os limites do catálogo vizinho. [Teste SQLite](../examples/cms/tree_advanced_test.go) · [Comparador HTTP](../scripts/comparar-artigos.py)

## Timestamp e CounterCache nas notas editoriais

A migração 010 cria `editorial_notes` e três contadores por usuário. `editorial_total` conta todas as notas, `editorial_open` conta as abertas e `editorial_priority` conta as abertas prioritárias. A criação preenche `recorded_at` e `revised_at`. Uma edição com mudanças avança `revised_at`. O evento explícito `Editorial.review` altera `reviewed_at`.

```go
notes.Timestamp = &orm.Timestamp{Events: map[orm.TimestampEvent][]string{
    orm.TimestampCreate: {"recorded_at", "revised_at"},
    orm.TimestampUpdate: {"revised_at"},
    "Editorial.review":  {"reviewed_at"},
}}
affected, err := notes.TouchByKey(ctx, orm.Key{id}, "Editorial.review")
```

```php
$this->addBehavior('Timestamp', ['events' => [
    'Model.beforeSave' => ['recorded_at' => 'new', 'revised_at' => 'always'],
    'Editorial.review' => ['reviewed_at' => 'existing'],
]]);
$this->touch($note, 'Editorial.review');
$this->updateAll(['reviewed_at' => $note->reviewed_at], ['id' => $note->id]);
```

No Go, cada `CounterField` recebe um `Predicate` opcional. A Table bloqueia os donos por ID em ordem crescente antes de modificar uma nota e usa `Refresh` na mesma transação. A referência configura `conditions` no behavior `CounterCache`. Numa transferência são recalculadas as contagens do dono anterior e do novo. [Timestamp Go](../orm/timestamp.go) · [CounterCache Go](../orm/counter_cache.go) · [Table do CMS](../examples/cms/model/table/editorial_notes.go) · [Table CakePHP](../reference/cakephp/src/Model/Table/EditorialNotesTable.php) · [Timestamp do CakePHP](https://book.cakephp.org/5.x/orm/behaviors/timestamp.html) · [CounterCache do CakePHP](https://book.cakephp.org/5.x/orm/behaviors/counter-cache.html)

| Rota | Corpo ou efeito |
| --- | --- |
| `POST /editorial-notes` | Cria uma nota do usuário autenticado com `{"subject":"Revisar índice","state":"open","priority":true}`. |
| `GET /editorial-notes/{id}` | Devolve campos e datas da nota ao responsável. |
| `POST /editorial-notes/edit` | Recebe `id`, `subject`, `state` e `priority`. `owner_id` permite transferir a nota. |
| `POST /editorial-notes/touch` | Recebe `{"id":1}` e grava a data de revisão. |
| `POST /editorial-notes/delete` | Recebe `{"id":1}`, remove a nota e reconcilia os contadores. |

`go -C examples/cms test -run TestBehaviorsDasNotasEditoriais -count=1 ./...` passou no SQLite com relógio controlado. Em bases fictícias novas, `python scripts/comparar-artigos.py --editorial --timestamp --detalhe --banco <dialeto> --base-teste <base> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. A comparação cobriu criação, edição, edição sem mudanças, `touch`, transferência e exclusão. Um `CHECK` no contador de destino fez falhar a transferência depois de alterar a nota. Uma leitura direta comparou os dados, as datas e os contadores antes e depois. [Teste SQLite](../examples/cms/editorial_notes_test.go) · [Comparador HTTP](../scripts/comparar-artigos.py)

## Eventos na publicação de artigos

`POST /article-events`, com sessão do CMS, recebe `{"title":"Publicação de exemplo","tag_string":"go"}` e devolve o ID, o slug e a sequência de eventos. Um listener de prioridade 1 executa antes da auditoria de prioridade 10. O corpo com `"stop":true` interrompe a publicação e devolve apenas a passagem pelo primeiro listener. O registro da aplicação também demonstra remover um listener antes do despacho.

```go
remove := app.On("CMS.beforePublish", 5, auditoriaTemporaria)
remove()
app.On("CMS.beforePublish", 1, verificarPublicacao)
stopped, err := app.Dispatch(ctx, "CMS.beforePublish", pedido)
```

```php
$events->on('CMS.beforePublish', ['priority' => 5], $auditoriaTemporaria);
$events->off('CMS.beforePublish', $auditoriaTemporaria);
$events->on('CMS.beforePublish', ['priority' => 1], $verificarPublicacao);
$stopped = $events->dispatch(new Event('CMS.beforePublish', $this, $pedido))->isStopped();
```

`TableEvents[T]` oferece registros tipados para consulta e gravação. O listener de `Model.beforeFind` pode ajustar a consulta, inclusive a da paginação. `SaveGraph` publica eventos antes e depois das regras, antes da gravação e depois dos vínculos. A notificação `Model.afterSaveCommit` ocorre após o commit, quando a conexão da transação já foi encerrada. Se esse listener devolver erro, `PostCommitError` acompanha o resultado gravado. [Eventos Go](../event/bus.go) · [Eventos da Table](../orm/table_events.go) · [Controller Go](../examples/cms/controller/article_events.go) · [Controller CakePHP](../reference/cakephp/src/Controller/ArticleEventsController.php) · [Eventos do CakePHP](https://book.cakephp.org/5.x/core-libraries/events.html)

Em bases fictícias novas, `python scripts/comparar-artigos.py --eventos --timestamp --detalhe --banco <dialeto> --base-teste <base> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. A comparação verificou a sequência de eventos, a remoção do listener, o bloqueio da operação, o vínculo com a tag e um único pós-commit. Um `CHECK` que rejeita a gravação do vínculo testou o rollback e a ausência do pós-commit. O teste SQLite também consultou o vínculo de dentro do listener pós-commit e verificou que um erro do listener retorna `PostCommitError` com a entidade gravada. [Teste do registro](../event/bus_test.go) · [Testes da Table](../examples/cms/article_events_test.go) · [Comparador HTTP](../scripts/comparar-artigos.py)

## Localizador de Tables e serviços no catálogo

`GET /article-catalog` devolve os títulos de todos os artigos e, na mesma resposta, o subconjunto de Lia. `Articles` e `LiaArticles` consultam a tabela física `articles`, com configuração própria por registro. No Go, `PublicArticles` também é um alias que aponta para a mesma instância de `Articles`. No CakePHP, `fetchTable()` resolve cada Table por seu alias.

```go
scope := dependencies.Scope(r.Context())
articles, err := container.Resolve(scope, publicArticlesKey)
```

```php
public function index(CatalogLabels $labels): void
{
    $articles = $this->fetchTable('Articles');
    $liaArticles = $this->fetchTable('LiaArticles');
    // A mesma instância de $labels formata os títulos das duas listas.
}
```

O `Registry` registra instâncias e fábricas por chaves tipadas. `Build` valida os aliases e prepara uma configuração independente para a aplicação. A fábrica `Shared` usa o contexto da aplicação e é chamada uma vez nessa configuração. Uma fábrica `PerRequest` usa o contexto do `Scope` da requisição. O formatador mantém um cache de títulos naquele escopo. `Replace` troca a fábrica no registro antes de construir outra configuração, como no teste que injeta um formatador substituto na action. Resoluções da mesma dependência e escopo compartilham também um eventual erro de inicialização. [Localizador Go](../container/registry.go) · [Registro do CMS](../examples/cms/routes_catalog.go) · [Action CakePHP](../reference/cakephp/src/Controller/ArticleCatalogController.php) · [TableLocator do CakePHP](https://book.cakephp.org/5.x/orm/table-objects.html#using-the-tablelocator) · [Injeção de dependências no CakePHP](https://book.cakephp.org/5.x/development/dependency-injection.html)

`go test -count=1 ./container` conferiu identidade entre aliases, substituição entre configurações, resolução concorrente, contextos e falhas. `go -C examples/cms test -run TestCatalogo -count=1 ./...` passou no SQLite e exercitou a mesma rota com um serviço substituto. `python scripts/comparar-artigos.py --catalogo --detalhe --banco <dialeto> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. [Testes do localizador](../container/registry_test.go) · [Teste HTTP](../examples/cms/article_catalog_test.go)

## Coleções de artigos

`GET /article-collections?take=2` usa os primeiros dois artigos em ordem de ID. A resposta agrupa por e-mail do autor, indexa os artigos por ID, combina ID e e-mail e soma o número de caracteres dos títulos. O limite padrão é 100. Com `take=0`, a resposta tem três objetos vazios e totais zerados.

```go
query := articles.Find().Contain(articles.Users).OrderByID()
rows := collection.Take(query.Iter(ctx), take)
items, err := collection.Collect(collection.Map(rows, articleDigest))
// Após verificar err, a action reaproveita a slice nos quatro cálculos.
byAuthor, err := collection.GroupBy(collection.FromSlice(items), authorEmail)
```

```php
$query = $articles->find()->contain(['Users'])->orderByAsc('Articles.id');
$items = new Collection((new Collection($query->all()))->take($take)->map($articleDigest)->toList());
$byAuthor = $items->groupBy('author')->toArray();
```

`Map` e `Take` trabalham à medida que o consumidor avança. Uma nova iteração de `Query.Iter` abre outra consulta e um `break` fecha o cursor. `Collect` guarda a projeção uma vez para os quatro cálculos. Associações carregadas com JOIN, como `Users`, permitem ler uma linha por vez. Associações em consultas separadas, como `Tags`, carregam um lote completo quando o percurso começa. [Coleções Go](../collection/collection.go) · [Action Go](../examples/cms/controller/article_collections.go) · [Action CakePHP](../reference/cakephp/src/Controller/ArticleCollectionsController.php) · [Coleções do CakePHP](https://book.cakephp.org/5.x/core-libraries/collections.html)

`python scripts/comparar-artigos.py --colecoes --catalogo --detalhe --banco <dialeto> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 em SQL Server 2025 (17.0.5065.9) e MySQL 8.4.13. O comparador conferiu a resposta padrão, o primeiro artigo, a resposta vazia e os erros 422 de limites inválidos. Em SQLite, o teste HTTP contou uma consulta para respostas com artigos e zero para `take=0`. O teste de iteração confirmou dois scans em ordem ao interromper antes da terceira linha, o erro de scan ao consumi-la, o fechamento do cursor nos dois caminhos e o carregamento em lote das tags. [Teste de coleções](../collection/collection_test.go) · [Testes do CMS](../examples/cms/article_collections_test.go)

## Validação composta de artigos

O CMS oferece três prévias via POST com sessão e JSON. Criação exige `title`. Edição em `/article-validation/edit/{slug}` consulta o artigo, verifica a autoria e exige `revision_note` quando o título enviado difere do atual. Importação exige `source` e uma lista `entries`, com título e código de origem por item. As três ações só validam.

| Rota | Exemplo de corpo válido |
| --- | --- |
| `/article-validation/create` | `{"title":"Nova pauta semanal"}` |
| `/article-validation/edit/primeira-pauta` | `{"title":"Pauta atualizada","revision_note":"Revisão semanal"}` |
| `/article-validation/import` | `{"source":"CMS-1","entries":[{"title":"Nova pauta semanal","source_id":"CMS-2"}]}` |

```go
// Na action de edição, com o artigo e a autoria já verificados.
err := articles.ValidateEdit(article, input)
```

```php
$errors = $articles->getValidator('previewEdit')->validate(
    $data, false, ['previousTitle' => $article->title],
);
```

Na Table do Vereda, `validation.Validators` escolhe um conjunto nomeado, `When` condiciona uma regra aos dados completos e `NestedMany` aplica um validador por item. A mesma regra de código recebe o método `MatchString` da expressão regular em `source` e em `source_id`. A Table do CakePHP usa o método `sourceCode` do provedor `table` nos dois campos e carrega as regras dos itens com `addNestedMany()`. Nas duas APIs, um erro da fonte pode chegar junto com `entries.0.title` e `entries.0.source_id` na mesma resposta 422. [Validação Go](../validation/validator.go) · [Table Go](../examples/cms/model/table/article_validation.go) · [Table CakePHP](../reference/cakephp/src/Model/Table/ArticlesTable.php) · [Validadores no CakePHP](https://book.cakephp.org/5.x/orm/validation.html) · [Validação condicional e aninhada no CakePHP](https://book.cakephp.org/5.x/core-libraries/validation.html)

`python scripts/comparar-artigos.py --validacao-composta --colecoes --formulario --detalhe --banco <dialeto> --base-teste <base> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. As três prévias devolveram os mesmos resultados. O teste de importação reuniu erros de tipo de item, código, título e presença, preservando os índices e os erros da raiz. A comparação conferiu os artigos antes e depois das prévias e exercitou também o formulário existente de criação. [Teste Go](../examples/cms/article_validation_test.go) · [Comparador](../scripts/comparar-artigos.py)

## Formulário de contato sem Table

Abra `GET /contact` no navegador ou envie JSON para a mesma rota. O formulário declara um remetente com nome e e-mail e uma mensagem entre 10 e 500 caracteres. Um envio válido gera uma prévia do recibo com o remetente e a contagem de caracteres. A ação de demonstração só calcula o recibo em memória.

```json
{"sender":{"name":"Lia","email":"lia@example.org"},"message":"Uma ótima revisão"}
```

```json
{"sender":{"name":"Lia","email":"lia@example.org"},"message_chars":17}
```

```go
contact := form.Contact(views)
mux.Handle("GET /contact", contact)
mux.Handle("POST /contact", contact)
```

```php
$contact = new ContactForm();
if ($contact->execute($data)) {
    $receipt = $contact->receipt();
}
```

`FormSchema` associa controles HTML como `sender[email]` aos campos da struct, enquanto as tags JSON descrevem o payload aninhado. As duas entradas chegam à mesma `FormAction`, que valida antes de chamar `Process` e devolve o resultado tipado. O CakePHP declara o esquema em `_buildSchema()`, as regras em `validationDefault()` e o recibo em `process()`. Respostas inválidas têm status 422. O HTML reapresenta o texto e as mensagens junto aos campos, e o JSON devolve os erros por caminho, como `sender.email`. [Formulário Go](../examples/cms/form/contact.go) · [Handler reutilizável](../web/standalone_form.go) · [Formulário CakePHP](../reference/cakephp/src/Form/ContactForm.php) · [Formulários sem modelo no CakePHP](https://book.cakephp.org/5.x/core-libraries/form.html)

`python scripts/comparar-artigos.py --contato --validacao-composta --detalhe --banco <dialeto> --base-teste <base> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. Foram comparados o formulário inicial, a reapresentação de valores e erros em HTML, tipos de campos inválidos, os erros do remetente aninhado em JSON e o recibo dos dois formatos. O teste Go contou as chamadas ao processamento e verificou zero em envios inválidos e uma por envio válido. [Teste HTTP](../examples/cms/contact_test.go) · [Comparador](../scripts/comparar-artigos.py)

## URLs das edições por nome e destino

`GET /edition-links` gera links para o artigo 10, com a query `q=pauta+recente`. O caminho de publicação fica sob `/portal`. A revista oferece JSON e TXT. O arquivo oferece JSON no mesmo caminho e em outro host. A prévia tem uma URL relativa à origem.

```go
destination := web.Destination{Controller: "Editions", Action: "view"}
options := web.RouteURL{
    Scheme: "https", Host: "revista.example.org", Extension: "json",
    Params: map[string]string{"id": "10"}, Query: url.Values{"q": {"pauta recente"}},
}
byName, err := router.URLForName("editions:json", options)
byDestination, err := router.URLForDestination(destination, options)
```

```php
$options = [
    'id' => 10, '_host' => 'revista.example.org', '_scheme' => 'https', '_port' => 443,
    '_ext' => 'json', '_method' => 'GET', '?' => ['q' => 'pauta recente'],
];
$byName = Router::url(['_name' => 'editions:json'] + $options);
$byDestination = Router::url(['controller' => 'Editions', 'action' => 'view'] + $options);
```

No Vereda, `NewRouterAt` aplica a base ao registro e à geração; `HandleRoute` define uma variante por host e extensão. As mesmas expressões regulares conferem os parâmetros recebidos e os usados para gerar o link. Um destino com várias variantes requer dados suficientes para selecionar uma delas. A extensão é retirada antes de entregar o parâmetro à action. No CakePHP, o escopo `/portal`, `setHost()`, `setPatterns()` e `setExtensions()` registram as condições, e a action exige uma extensão. [Router Go](../web/route_options.go) · [Rotas do CMS Go](../examples/cms/routes_editions.go) · [Rotas CakePHP](../reference/cakephp/config/routes.php) · [Roteamento no CakePHP](https://book.cakephp.org/5.x/development/routing.html)

`python scripts/comparar-artigos.py --reverse-routing --recursos --rotas --detalhe --banco <dialeto> --base-teste <base> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. O comparador seguiu os links na porta local usando os hosts fictícios e verificou o artigo, a query e o formato. Confirmou HTTP 404 para host, ID, extensão ou base incorretos. A mesma execução verificou os recursos REST e as rotas nomeadas do prefixo Admin. Os testes Go cobriram também porta explícita, query com acento e sinal de mais e destinos ambíguos. [Testes do router](../web/route_options_test.go) · [Teste do CMS](../examples/cms/editions_test.go) · [Comparador](../scripts/comparar-artigos.py)

## Componentes e revalidação nas páginas do jornal

`GET /journal/sobre` e `GET /journal-preview/criterios` usam duas actions com o mesmo catálogo de páginas e o mesmo componente. O identificador da rota só seleciona páginas cadastradas. Cada página tem um `ETag` de versão informado pela aplicação e uma data `Last-Modified`. O layout público é fixo e as respostas normais dessas páginas não emitem cookie de formulário.

```go
pages := web.Pages(views, "page", catalog)
controller := web.NewController(journalComponent(), web.CheckHTTPCache())
mux.Handle("GET /journal/{page}", controller.Handle(journalAction("display", pages)))
mux.Handle("GET /journal-preview/{page}", controller.Handle(journalAction("preview", pages)))
```

```php
$this->loadComponent('JournalTrace');
$this->loadComponent('CheckHttpCache');
$this->setResponse($this->getResponse()->withEtag($etag)->withModified($modified));
```

O cabeçalho `X-Controller-Trace` registra `beforeFilter`, `startup`, a action, `beforeRender`, a passagem para renderizar e `afterFilter`. Com `?closed=1`, o primeiro callback responde 403 e encerra a ação. Na revalidação bem-sucedida, o componente retorna 304 sem corpo, pula a renderização e executa `afterFilter`. Quando o cliente envia os dois validadores, `If-None-Match` prevalece. A referência deixa a verificação a cargo de `CheckHttpCache` após retirar a condição de data nesse caso. [Ciclo Go](../web/controller.go) · [Cache HTTP Go](../web/http_cache.go) · [Jornal Go](../examples/cms/routes_journal.go) · [Controller CakePHP](../reference/cakephp/src/Controller/JournalController.php) · [Components do CakePHP](https://book.cakephp.org/5.x/controllers/components.html)

`python scripts/comparar-artigos.py --jornal --reverse-routing --formulario --detalhe --banco <dialeto> --base-teste <base> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. A comparação conferiu a ordem dos callbacks nas duas actions, a interrupção, os validadores em visitas iniciais, a ausência de renderização em 304, a revalidação por HEAD e o 404 para página fora do catálogo. A regressão dos formulários confirmou que origem cruzada e tokens ausentes ou inválidos continuam recebendo HTTP 403. [Testes Go](../web/controller_test.go) · [Teste do CMS](../examples/cms/journal_test.go) · [Comparador](../scripts/comparar-artigos.py)

## Uploads, sessões e políticas por escopo

| Rota | Comportamento |
| --- | --- |
| `POST /service/intake/upload` | Com sessão e `X-CSRF-Token`, recebe um arquivo no campo multipart `attachment`. O corpo admite 128 KiB e o arquivo admite 64 KiB. A resposta contém nome, tamanho e SHA-256. O conteúdo é descartado após a leitura. |
| `GET /service/intake/status` | A origem fictícia `https://redacao.example.org` pode consultar o status. O preflight valida método e cabeçalhos. A cota por endereço remoto é de duas consultas por minuto. |
| `GET /service/catalog/status` | Tem cota independente de quatro consultas por minuto. |
| `GET /users/logout` | Revoga a sessão no armazenamento e expira o cookie do navegador. |

```go
limits := web.UploadLimits{BodyBytes: 128 << 10, FileBytes: 64 << 10, MemoryBytes: 8 << 10, MaxFiles: 1}
handler := limits.Middleware(web.JSON(receiveUpload))
intake := router.Scope("/intake", "intake:").With(cors.Middleware, limiter.Middleware)
```

```php
$file = $this->request->getUploadedFile('attachment');
$intake->applyMiddleware('intakeCors', 'intakeRate');
$this->request->getSession()->destroy();
```

O middleware Go limita o corpo durante a leitura, confere quantidade e tamanho e remove os temporários ao sair, inclusive quando o arquivo excede a cota. O PHP recebe os arquivos já processados pelo servidor e aplica os limites da rota antes de lê-los. A sessão Go em memória vence 8 horas após o login e o identificador muda a cada autenticação. A referência usa a sessão nativa do PHP. As cotas do Go ficam em memória por processo e as da referência usam um arquivo bloqueado por base e escopo. Um preflight permitido recebe 204 sem consumir cota e pedidos excedentes recebem 429 com `Retry-After`. [Upload Go](../web/uploads.go) · [Sessão Go](../web/server_session.go) · [CORS Go](../web/cors.go) · [Cotas Go](../web/rate_limit.go) · [Rotas do CMS](../examples/cms/routes_http_policies.go) · [HTTP no CakePHP](https://book.cakephp.org/5.x/controllers/request-response.html) · [Sessões do CakePHP](https://book.cakephp.org/5.x/development/sessions.html)

`python scripts/comparar-artigos.py --politicas-http --jornal --detalhe --banco <dialeto> --base-teste <base> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e MySQL 8.4.13. A comparação conferiu o recibo, os limites de arquivo e corpo (413), o arquivo ausente (422), a revogação usando novamente o cookie antigo e os preflights e cotas de cada escopo. Os testes Go verificaram o temporário enquanto o handler lia o arquivo e sua remoção após sucesso ou recusa, além da expiração da sessão e da renovação da janela da cota. [Testes do framework](../web/http_policies_test.go) · [Teste do CMS](../examples/cms/http_policies_test.go) · [Comparador](../scripts/comparar-artigos.py)

## CSP, HTTPS e erros correlacionados

O CMS aplica `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin` e a política CSP declarada em `cmsSecurity`. `web.SecurityHeaders` também admite CSP em modo de relatório. O middleware `web.HTTPS` redireciona GET para o host canônico configurado, conserva caminho e query, e emite HSTS em TLS ou quando um proxy explicitamente confiável confirma HTTPS.

```go
errors := web.ErrorHandler{Views: views, Logger: slog.Default()}
handler := security.Middleware(errors.Middleware(mux))
return web.HTTPError{
    Status: http.StatusConflict, Message: "A revisão já foi encerrada.",
    Cause: errRevisionClosed,
}
```

```php
$security = (new SecurityHeadersMiddleware())->noSniff()
    ->setXFrameOptions(SecurityHeadersMiddleware::DENY)->setReferrerPolicy('same-origin');
$https = new HttpsEnforcerMiddleware([
    'disableOnDebug' => false, 'statusCode' => 308, 'hsts' => ['maxAge' => 86400],
]);
```

Para exercitar as políticas de laboratório, configure `VEREDA_HTTP_DIAGNOSTICS=1` nos dois processos. `/diagnostics/domain` retorna 409 com a mensagem pública. `/diagnostics/panic` retorna 500 com a mensagem genérica. O cabeçalho `Accept` seleciona HTML ou JSON e `X-Request-ID` permite encontrar o erro e seus detalhes no log. Um panic depois que a resposta começou é registrado e encerra a conexão em curso. `GET /diagnostics/secure?q=1%2B2` redireciona para o host fictício `cms.example.org`. [Cabeçalhos Go](../web/security_headers.go) · [Renderer e logger Go](../web/error_handler.go) · [Exemplo Go](../examples/cms/routes_diagnostics.go) · [Middleware CakePHP](../reference/cakephp/src/Middleware/CorrelatedErrorMiddleware.php) · [HTTPS no CakePHP](https://book.cakephp.org/5.x/security/https-enforcer.html) · [Erros no CakePHP](https://book.cakephp.org/5.x/development/errors.html)

`python scripts/comparar-artigos.py --diagnosticos-http --diagnosticos-log-go <stderr-go> --diagnosticos-log-cake <logs/error.log> --jornal --detalhe --banco <dialeto> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e MySQL 8.4.13. O comparador verificou 409 e 500 em HTML e JSON, a preferência de `Accept`, a correlação nos arquivos de log e o redirecionamento 308 ao host canônico. A comparação rodou sobre HTTP local. Um teste Go estabeleceu uma conexão TLS real e verificou HSTS. Outros testes cobriram proxy confiável e panic depois do primeiro byte da resposta. [Testes de erros](../web/error_handler_test.go) · [Testes de HTTPS](../web/security_headers_test.go) · [Teste HTTP do CMS](../examples/cms/diagnostics_test.go) · [Comparador](../scripts/comparar-artigos.py)

## Resumo editorial em dois idiomas

`GET /editorial-summary?locale=pt-BR` e `GET /editorial-summary?locale=en-US` consultam a mesma contagem de artigos. `&article=10` mostra o singular e um ID fictício ausente mostra a forma de zero de cada idioma. A aplicação usa inglês como fallback. No domínio `editorial`, a mensagem sobre o calendário existe só em inglês, então também demonstra o fallback de uma chave em uma resposta portuguesa.

```go
tr := i18n.Translator{Catalog: catalogs, Locale: locale, Fallback: language.AmericanEnglish}
title := tr.Text("editorial", "title")
articles := tr.Count("editorial", "article", count)
```

```php
$title = __d('editorial', 'title');
$articles = __dn('editorial', '%d article', '%d articles', $count, $count);
```

O mesmo orçamento fictício em BRL aparece como `R$ 1.234,56` ou `R$ 1,234.56`. O CMS Go declara o layout de data e fuso para cada idioma e usa os dados de localização de `golang.org/x/text` para plural, números e moeda. A referência usa `Cake\I18n\Number` e `DateTime`. O relógio de demonstração está fixo em `2025-03-01T02:30:00Z`. Esse instante ainda é 28 de fevereiro em São Paulo e Nova York. O início da semana cai na segunda ou no domingo conforme o perfil do exemplo. A revisão mensal do dia 31 ocorre no último dia dos meses mais curtos, mantendo o horário local de 9h. [Catálogo Go](../i18n/catalog.go) · [Calendário Go](../calendar/calendar.go) · [Controller CakePHP](../reference/cakephp/src/Controller/EditorialSummaryController.php) · [I18n no CakePHP](https://book.cakephp.org/5.x/core-libraries/internationalization-and-localization.html)

`python scripts/comparar-artigos.py --resumo-editorial --detalhe --banco <dialeto> --go <porta> --cake <porta>` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e MySQL 8.4.13, com catálogo limpo na referência. A comparação conferiu singular, plural, zero, idioma de fallback, número, moeda e datas. O teste Go percorreu fevereiro bissexto, a troca de horário de verão e meses com 30 ou 31 dias. Uma ocorrência no horário local inexistente foi pulada. [Testes do catálogo](../i18n/catalog_test.go) · [Testes de calendário](../calendar/calendar_test.go) · [Teste HTTP do CMS](../examples/cms/i18n_test.go)

## Cliente HTTP contra um servidor local

O Vereda compõe o cliente da biblioteca padrão com transporte, prazo, cabeçalhos e redirecionamento configuráveis. Para configurar TLS, passe um `http.Transport` com a política e as raízes de confiança da aplicação. `Client.Do` devolve a resposta e o total de tentativas. O chamador fecha o último corpo recebido. O timeout do cliente vale por tentativa e o contexto da requisição limita a operação inteira, inclusive a espera entre tentativas. Um corpo só pode ser reenviado se a requisição disponibilizar `GetBody`.

```go
client := httpclient.New(httpclient.Options{
    Timeout: time.Second,
    Headers: http.Header{"X-Editorial-Source": {"vereda-lab"}},
    Retry: httpclient.Retry{
        MaxAttempts: 3,
        ShouldRetry: func(method string, status int, err error) bool {
            return method == http.MethodGet && err == nil && status == http.StatusServiceUnavailable
        },
    },
})
result, err := client.Do(request)
```

```php
$client = new Client(['timeout' => 1, 'redirect' => false, 'ssl_verify_peer' => true]);
$response = $client->get($url, [], ['headers' => ['X-Editorial-Source' => 'vereda-lab']]);
```

No CMS, `GET /network-check/{scenario}` usa as origens de loopback fornecidas ao iniciar as aplicações. A referência repete o GET com 503 no código da aplicação. O cenário de cancelamento da comparação coloca o sinal antes do primeiro envio. Os testes Go também cancelam uma requisição em andamento e a espera do retry.

```powershell
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=localhost' -addext 'subjectAltName=IP:127.0.0.1' -keyout fixture-key.pem -out fixture-cert.pem
python scripts/http-fixture.py --port 18120 --tls-port 18121 --cert fixture-cert.pem --key fixture-key.pem
```

Em cada terminal dos apps, configure as origens antes de iniciar o servidor. O certificado de teste é autossinado e o cenário `certificate` deve registrar a rejeição.

```powershell
$env:VEREDA_HTTP_FIXTURE = 'http://127.0.0.1:18120'
$env:VEREDA_TLS_FIXTURE = 'https://127.0.0.1:18121'
python scripts/comparar-artigos.py --cliente-http --detalhe --go 8080 --cake 8765
```

[Cliente Go](../httpclient/client.go) · [Fixture HTTP/TLS](../scripts/http-fixture.py) · [Referência em CakePHP](../reference/cakephp/src/Controller/NetworkCheckController.php) · [Cliente HTTP do CakePHP](https://book.cakephp.org/5.x/core-libraries/httpclient.html)

A comparação `--cliente-http --detalhe` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. Conferiu o cabeçalho recebido pelo servidor local, 503 seguido de sucesso em duas tentativas, 404 em uma tentativa, redirect desabilitado, timeout, rejeição de certificado e cancelamento antes do envio. Os testes Go cobriram também o limite de tentativas, corpos reproduzíveis, TLS com uma raiz confiável e cancelamento durante a requisição e o intervalo de retry. [Testes do cliente](../httpclient/client_test.go) · [Teste do CMS](../examples/cms/http_client_test.go)

## Sessão, Basic e escopo de autoria

`GET /api/access/articles` lista os artigos do autor autenticado, em ordem de ID. `GET /api/access/articles/{id}` também verifica a autoria. As duas rotas aceitam o cookie do login ou HTTP Basic com o mesmo identificador de e-mail e senha. O JSON indica a estratégia escolhida em `method`.

```go
scope := router.Scope("/api/access", "access:").With(
    web.Authenticate(authn.Label, basic, authn.SessionStrategy()),
    web.RequireAPI[entity.User](`Basic realm="Vereda CMS"`),
)
query, err := policy.ScopeOwner(ctx, articles.Find())
```

```php
$query = $this->Authorization->applyScope($this->fetchTable('Articles')->find(), 'owned');
$allowed = $this->Authorization->can($article, 'viewInAdmin');
```

A declaração põe Basic primeiro. Se chegar um cabeçalho `Authorization` inválido, a resposta é 401 mesmo quando há uma sessão válida. O cliente anônimo também recebe 401, com `WWW-Authenticate`. Um artigo de outro autor recebe 403. O escopo de listagem inclui `articles.user_id` no SQL. A interface HTML administrativa reutiliza o escopo. A referência usa os autenticadores e identificadores do plugin Authentication e as políticas ORM do plugin Authorization.

O exemplo aceita HTTP Basic pelo loopback do laboratório e por HTTPS. Para experimentar com o CMS em execução no modo de demonstração, use o usuário fictício.

```powershell
curl.exe -u "lia@example.org:vereda-lab" http://127.0.0.1:8080/api/access/articles
```

[Estratégias Go](../web/auth_strategy.go) · [Política Go](../examples/cms/policy/article.go) · [Escopo CakePHP](../reference/cakephp/src/Policy/ArticlesTablePolicy.php) · [AuthorizationComponent](https://book.cakephp.org/authorization/3/component.html)

`comparar-artigos.py --acesso --rotas --detalhe` passou com CakePHP 5.4.5 em bases fictícias no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. A comparação conferiu sessão, Basic, precedência com cookie, desafio 401, autoria na listagem e no detalhe, artigo ausente e painel administrativo. Os testes em Go confirmaram o predicado de autoria no SQL, o tratamento de erros e a recusa de Basic por HTTP fora do loopback. `go test -count=1` e `go vet` passaram nos três módulos. [Testes do middleware](../web/auth_strategy_test.go) · [Teste HTTP do CMS](../examples/cms/access_test.go)

## Elements, Cells, blocos e temas

`GET /reading-room/inicio` e `GET /reading-room/caderno` exibem a mesma Cell de artigo em destaque. Um carregador tipado consulta o artigo fictício 10 usando o contexto da requisição. A Cell tem seu próprio template e chama um Element para o rótulo.

```gotemplate
{{template "cell/featured" (cell "featured")}}
{{template "element/featured-label" .}}
```

```php
<?= $this->cell('Featured')->render() ?>
<?= $this->element('featured_label') ?>
```

O layout declara um título lateral padrão com `{{block "sidebar-title" .}}`. Caderno redefine esse bloco e seleciona um tema por página. O tema substitui o arquivo `element/featured-label.html` que tem o mesmo caminho relativo na base. Os demais templates vêm da base. O Go usa o escape contextual de `html/template`. A referência CakePHP 5.4.5 usa `assign()` e `fetch()` para blocos, `setTheme()` para o plugin Caderno e `h()` nos dados de texto.

```powershell
curl.exe http://127.0.0.1:8080/reading-room/inicio
curl.exe http://127.0.0.1:8080/reading-room/caderno
python scripts/comparar-artigos.py --sala-leitura --jornal --html --go 8080 --cake 8765
```

[Código da aplicação em Go](../examples/cms/routes_reading_room.go) · [Cell em CakePHP](../reference/cakephp/src/View/Cell/FeaturedCell.php) · [Guia de Views](https://book.cakephp.org/5.x/views.html) · [Guia de Cells](https://book.cakephp.org/5.x/views/cells.html)

`comparar-artigos.py --sala-leitura --jornal --html` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. A comparação visitou primeiro o Caderno e depois o Início, verificou o conteúdo do banco, o layout, o bloco lateral, os dois rótulos e o escape. O teste HTTP em SQLite alterou o título no banco para verificar o escape dos dados da Cell. Os testes do renderizador cobriram temas simultâneos, escape em atributo e propagação de erro. `go test -count=1` e `go vet` passaram no Vereda, no CMS e na livraria. [Testes do renderizador](../view/view_test.go) · [Teste HTTP do CMS](../examples/cms/reading_room_test.go)

## Navegação, ativos e formatos

`GET /portal/catalogo/10` renderiza o template de artigo, cujo breadcrumb aponta para a rota nomeada do catálogo. O CSS é servido de um sistema de arquivos embutido no executável. O mesmo caminho com `.json` ou `.xml` serializa os dados do artigo sem as informações de navegação. A extensão escolhe a apresentação mesmo quando o cabeçalho `Accept` pede outro formato. Um artigo ausente retorna 404 no formato da rota.

```go
router := web.NewRouterAt(mux, "/portal")
cssURL, err := router.AssetURL("assets/catalog.css")
handler := web.Present(web.Presentation{Format: web.XMLFormat}, readArticle)
```

O template HTML chama `vereda/link`, `vereda/stylesheet` e `vereda/breadcrumbs` com dados comuns do Go. O `html/template` aplica o escape conforme o contexto. A versão em CakePHP 5.4.5 usa `HtmlHelper` e `BreadcrumbsHelper` e seleciona entre um template, `JsonView` e `XmlView` pela extensão. Os títulos passados ao `BreadcrumbsHelper` são escapados com `h()`.

```powershell
curl.exe http://127.0.0.1:8080/portal/catalogo/10
curl.exe http://127.0.0.1:8080/portal/catalogo/10.json
curl.exe http://127.0.0.1:8080/portal/catalogo/10.xml
python scripts/comparar-artigos.py --formatos --sala-leitura --html --go 8080 --cake 8765
```

[Catálogo em Go](../examples/cms/routes_portal_catalog.go) · [Catálogo em CakePHP](../reference/cakephp/src/Controller/PortalCatalogController.php) · [Guia de JSON e XML](https://book.cakephp.org/5.x/views/json-and-xml-views.html) · [Guia de Breadcrumbs](https://book.cakephp.org/5.x/views/helpers/breadcrumbs.html)

`comparar-artigos.py --formatos --sala-leitura --html` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. Validou o CSS servido, o link e a query do breadcrumb, o item atual, o escape de texto, a seleção por URL com `Accept` divergente, os dados serializados e os status 200/404. O teste HTTP em SQLite alterou o título no banco para conferir o escape. `go test -count=1` e `go vet` passaram nos três módulos. [Teste HTTP do catálogo](../examples/cms/portal_catalog_test.go) · [Testes de URL e XML](../web/presentation_test.go)

## Utilitários de dados, texto e arquivos

`GET /utility-catalog` usa o artigo fictício 10 para montar um documento de catálogo. O exemplo grava e lê `catalog.json` em um diretório temporário, atualiza um título por caminho, extrai os títulos em ordem e produz uma árvore de seções a partir de registros planos.

```go
before, found := nested.Get(document, "catalog.entries.0.title")
updated, err := nested.Set(document, "catalog.entries.0.title", "Ação & Café")
titles, err := nested.Extract(updated, "catalog.entries.{n}.title")
```

```php
$before = Hash::get($document, 'catalog.entries.0.title');
$updated = Hash::insert($document, 'catalog.entries.0.title', 'Ação & Café');
$titles = Hash::extract($updated, 'catalog.entries.{n}.title');
```

`Set` copia os objetos e listas do caminho, cria chaves de objeto ausentes e exige índices já presentes em listas. `Extract` percorre listas com `{n}` e chaves de objetos em ordem lexical com `{s}`. `Nest` preserva a ordem dos irmãos e retorna erro para IDs duplicados, pais ausentes e ciclos. Os caminhos `{n}.id` e `{n}.parent_id` identificam os registros planos na chamada de `Hash::nest()` da referência. [Guia de Hash](https://book.cakephp.org/5.x/core-libraries/hash.html)

A inflexão inglesa cobre regras regulares e exceções comuns das convenções de nomes. O exemplo usa NFC para compor acentos, `text.Slug` para produzir `Acao-Cafe` e `encoding/json` e `encoding/xml` para reconstruir os dados do artigo. `crypto/rand` gera 32 bytes e `hmac.Equal` confere igualdade em tempo constante para entradas do mesmo comprimento. A resposta mostra só o comprimento e os resultados da comparação. O CakePHP 5.4.5 usa `Inflector`, `Normalizer`, `Text`, `Xml`, `Security::randomBytes()` e `hash_equals()`. [Inflector](https://book.cakephp.org/5.x/core-libraries/inflector.html) · [XML](https://book.cakephp.org/5.x/core-libraries/xml.html) · [Security](https://book.cakephp.org/5.x/core-libraries/security.html)

```powershell
curl.exe http://127.0.0.1:8080/utility-catalog
python scripts/comparar-artigos.py --utilitarios --formatos --html --go 8080 --cake 8765
```

[Caminhos em Go](../nested/path.go) · [Árvore em Go](../nested/tree.go) · [Inflexão em Go](../text/inflect.go) · [Exemplo Go](../examples/cms/routes_utilities.go) · [Referência CakePHP](../reference/cakephp/src/Controller/UtilityCatalogController.php)

`comparar-artigos.py --utilitarios --formatos --html` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. Verificou a estrutura completa da resposta, a igualdade dos dados JSON e XML e o resultado positivo e negativo da comparação de bytes. Os testes Go conferiram caminhos ausentes e nulos, preservação do documento original, hierarquias inválidas, título com caracteres especiais em SQLite e limpeza da fixture no sistema de arquivos. `go test -count=1` e `go vet` passaram nos três módulos. [Testes de caminhos e árvores](../nested/nested_test.go) · [Teste HTTP e de diretório temporário](../examples/cms/utilities_test.go)

## Configuração, bootstrap e plugins

`GET /plugin-catalog` é registrado por um plugin que resolve seu próprio serviço no contêiner e retorna os títulos do banco em ordem de ID. O rótulo vem, em ordem, do arquivo do plugin, do arquivo do CMS e de `VEREDA_CATALOG_LABEL`, se definida. As camadas Go carregam objetos JSON em uma struct. A referência CakePHP 5.4.5 usa `Configure::load()` e `Configure::write()`.

```go
builder := app.New(app.Plugin{
    Name: "Catalog", Services: registerServices, Events: registerEvents, Routes: registerRoutes,
})
handler, err := builder.Start(ctx)
```

`Start` valida nomes, prepara serviços e listeners, dispara `App.bootstrap`, registra as rotas e dispara `App.ready`. Cada Builder aceita uma chamada de inicialização. Se uma etapa falhar, o chamador recebe o erro sem um handler publicado. `app.Retry` repete somente a operação indicada, de acordo com a classificação do erro, o limite de tentativas e o contexto. A sondagem fictícia do catálogo falha uma vez e se recupera na segunda tentativa. Com `VEREDA_CATALOG_ATTEMPTS=1`, o CMS Go encerra a inicialização com erro.

Na referência, `BasePlugin` registra o serviço, a rota e os listeners. O exemplo usa `Application.buildContainer` e um evento de prontidão disparado após registrar a rota. `CommandRetry` recebe o número de repetições, enquanto `app.Retry` recebe o total de tentativas. [Configuração do CakePHP](https://book.cakephp.org/5.x/development/configuration.html) · [Plugins no CakePHP](https://book.cakephp.org/5.x/plugins.html) · [API de CommandRetry](https://api.cakephp.org/5.4/class-Cake.Core.Retry.CommandRetry.html)

```powershell
curl.exe http://127.0.0.1:8080/plugin-catalog
python scripts/comparar-artigos.py --plugin-catalogo --catalogo --utilitarios --html --go 8080 --cake 8765
```

Para comparar com o rótulo sobrescrito, exporte `VEREDA_CATALOG_LABEL` ao iniciar cada servidor e passe o mesmo valor em `--rotulo-plugin`.

`comparar-artigos.py --plugin-catalogo --catalogo --utilitarios --html --detalhe` passou no SQL Server 2025 (17.0.5065.9) com o rótulo do CMS e no MySQL 8.4.13 com o rótulo do ambiente. A comparação fez duas requisições seguidas por servidor e verificou a ordem das fases, duas tentativas e os títulos. Testes Go verificaram configuração inválida, inicialização duplicada e concorrente, falha de bootstrap, interrupção, limite e cancelamento. No PHP, uma verificação direta conferiu a recusa de repetir o bootstrap e a propagação do erro com uma tentativa. `go test -count=1` e `go vet` passaram nos três módulos. [Plugin Go](../examples/cms/routes_plugin_catalog.go) · [Plugin CakePHP](../reference/cakephp/src/Plugin/CatalogPlugin.php) · [Testes de inicialização](../app/app_test.go)

## Suíte de integração reutilizável

`testsuite.WithFixtures` prepara dados dentro de uma transação e entrega à aplicação a conexão do caso. O rollback acontece ao sair, inclusive depois de falha de preparação, falha de inicialização ou prazo esgotado. O CMS usa a mesma fixture em dois casos independentes e confere que a pauta volta ao título inicial em cada teste e desaparece após o rollback.

```go
err := testsuite.WithFixtures(t.Context(), db, []testsuite.Fixture{suiteArticle},
    func(ctx context.Context, conn orm.Queryer) error {
        browser := testsuite.NewBrowser(t, routes(conn, orm.SQLite))
        // Faça login e consulte a rota com os cookies que o servidor devolveu.
        return nil
    })
```

O navegador de teste mantém um conjunto de cookies próprio, preserva as respostas de redirecionamento para asserção e usa o prazo da requisição. `Watch` registra uma projeção dos eventos do bus. `Logs` fornece um logger `slog` com captura estruturada e `Mailbox[T]` recebe mensagens em memória. O teste de pós-commit usa outro banco SQLite descartável, sem a transação externa da fixture, e confirma que o listener consegue ler o registro já persistido. A referência CakePHP 5.4.5 usa `IntegrationTestTrait`, `TransactionStrategy`, `EventList`, `LogTestTrait` e `EmailTrait`. [Guia de testes do CakePHP](https://book.cakephp.org/5.x/development/testing.html)

```powershell
go test ./testsuite
go -C examples/cms test -run '^TestSuite' .
```

Na cópia CakePHP preparada pelo README, use PHP com `pdo_sqlite`, PHPUnit 11.5 e as dependências de desenvolvimento do Composer. A partir da raiz do Vereda, aponte a suíte para o mesmo esquema e os mesmos dados fictícios do CMS Go.

```powershell
$cake = Join-Path $env:LOCALAPPDATA 'Vereda/cake-cms'
$env:VEREDA_CMS_FIXTURES = (Resolve-Path examples/cms/data).Path
composer --working-dir="$cake" install --no-scripts
Copy-Item reference/cakephp/tests/* "$cake/tests" -Recurse -Force
Push-Location $cake
php vendor/bin/phpunit --no-configuration --bootstrap tests/bootstrap-suite.php tests/TestCase/Integration
Pop-Location
```

[Helpers Go](../testsuite) · [Testes de integração Go](../examples/cms/integration_suite_test.go) · [Testes de integração CakePHP](../reference/cakephp/tests/TestCase/Integration)

As suítes nativas passaram em SQLite. O PHPUnit 11.5.58 executou 3 testes e 26 asserções. A suíte Go conferiu também rollback após erro de fixture e de inicialização, prazo da transação e da requisição e isolamento de cookies. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. A regressão HTTP `comparar-artigos.py --eventos --acesso --plugin-catalogo --html --detalhe --base-teste <base>` passou no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13 com CakePHP 5.4.5. Essa execução conferiu sessão, login, publicação, rollback e pós-commit em bases fictícias.

## Console e comandos do catálogo

O pacote `console` registra comandos por nome. Um nome com espaço, como `catalog list`, cria o grupo `catalog`, como o `defaultName()` com espaço do CakePHP. Cada comando declara argumentos posicionais e opções com escolhas, padrão e opções booleanas. A validação acontece antes da action, e `Invocation` entrega os valores já conferidos.

```go
program := console.New("cms")
err := program.Register(console.Command{
    Name: "catalog list", Summary: "Lista artigos do catálogo.",
    Arguments: []console.Argument{{Name: "author", Required: true, Choices: []string{"all", "lia", "rui"}}},
    Options:   []console.Option{{Name: "format", Default: "text", Choices: []string{"text", "json"}}},
    Run:       list,
})
code := program.Execute(ctx, os.Args[1:], console.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
```

`catalog preview` pergunta o autor com `Invocation.Ask` quando o argumento falta e chama `catalog list` com `Invocation.Call`, que reaproveita a entrada e a saída da execução atual. É o equivalente de `ConsoleIo::ask()` e `Command::executeCommand()`. `help` e `--help` publicam o uso, os argumentos, as escolhas e os padrões. `completion` devolve subcomandos, opções e valores possíveis, inclusive de uma opção que espera valor. O CakePHP separa esses casos em `completion subcommands` e `completion options`.

Os códigos de saída seguem a convenção dos programas Unix: 0 para sucesso, 1 para falha da action e 2 para uso inválido (argumento ausente, escolha fora da lista, opção desconhecida ou sem valor). O CakePHP devolve 1 nos dois casos de erro. A entrada encerrada sem resposta também resulta em 1 nas duas versões. Para testar, passe buffers em `Streams`, como o `ConsoleIntegrationTestTrait` faz com o `ConsoleIo` em memória.

O comando do CMS fica em [`examples/cms/cmd/cms`](../examples/cms/cmd/cms/main.go) e abre o banco com [`data.Open`](../examples/cms/data/open.go), a mesma função do servidor HTTP. A referência usa [`CatalogListCommand`](../reference/cakephp/src/Command/CatalogListCommand.php) e [`CatalogPreviewCommand`](../reference/cakephp/src/Command/CatalogPreviewCommand.php), descobertos pelo `bin/cake`. No console, o `CommandRunner` carrega as rotas antes de montar o contêiner, por isso o plugin do catálogo só registra suas fases quando o serviço existe. [Console do CakePHP](https://book.cakephp.org/5.x/console-commands.html) · [Completion](https://book.cakephp.org/5.x/console-commands/completion.html)

```powershell
go -C examples/cms run ./cmd/cms catalog list lia --format json
go -C examples/cms run ./cmd/cms catalog preview
go -C examples/cms run ./cmd/cms completion catalog list --format ""
.\scripts\validar-cms.ps1 -Console
```

`scripts/validar-cms.ps1` cria uma base fictícia em cada banco, sincroniza a referência na cópia de laboratório do CakePHP, compila o CMS e roda o comparador. Com `-Console`, o comparador executa os dois binários de linha de comando com os mesmos argumentos e a mesma entrada. Com `-Comparar`, inicia os servidores HTTP em portas livres e repassa os sinalizadores ao comparador.

`comparar-artigos.py --console` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9, `vereda_teste_957fef81563e`) e no MySQL 8.4.13 (`vereda_teste_3edf9f935f63`). Para os três autores, conferiu a listagem direta em JSON e texto, a mesma listagem encadeada, a pergunta interativa, a ajuda, os candidatos de completion, três entradas inválidas com diagnóstico e a entrada vazia. A regressão `--plugin-catalogo --catalogo --html --detalhe` passou no SQL Server (`vereda_teste_b6c2a054da53`) depois do ajuste no plugin. Os testes Go cobrem registro inválido e duplicado, cópia defensiva das declarações, `--` literal, contexto cancelado e falha da action. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. [Pacote console](../console) · [Testes](../console/console_test.go) · [Teste do comando do CMS](../examples/cms/cmd/cms/main_test.go)

## Bake de aplicações e comandos

`vereda bake project` transforma uma pasta vazia em um módulo Go com servidor HTTP, rota e teste, configuração em camadas, o executável de console em `cmd/<nome>` com o comando `hello` e o `vereda-bake.json`. O `go.mod` declara o gerador com a diretiva `tool`, então dentro do projeto ele roda como `go tool vereda`, no papel do `bin/cake bake`. É o equivalente do `composer create-project cakephp/app` seguido do Bake.

```powershell
go run ./cmd/vereda bake project ..\minhaapp --module example.com/minhaapp --replace .
cd ..\minhaapp
go mod tidy
go run ./cmd/minhaapp hello
go tool vereda bake command "report daily"
go run ./cmd/minhaapp report daily
```

`bake command` gera o comando e o teste com IO em memória. Cada arquivo de comando se acrescenta à lista `commands` num `init`, e o `main` do console registra a lista, como o `CommandCollection` descobre as classes em `src/Command`. Um nome com espaço vira subcomando.

O `vereda-bake.json` guarda a pasta dos comandos, a pasta de templates locais e a política para arquivos existentes. Um arquivo em `bake/templates` com o nome de um template embutido, como `command/command.go.tmpl`, substitui só esse template. No CakePHP, o mesmo papel cabe a `templates/plugin/Bake`. Os demais arquivos continuam vindo do framework.

| Política | Arquivo existente | No CakePHP |
| --- | --- | --- |
| `skip` (padrão) | Fica como está e aparece como `mantido` | Resposta `n`, padrão sem terminal interativo |
| `update` (`--update`) | Regravado só se o hash coincidir com o da última geração, em `.bake/manifest.json`; editado aparece como `editado` | — |
| `force` (`--force`) | Sobrescrito | `--force` ou resposta `a` |

Caminhos fora da raiz são recusados antes de gravar. O `bake all` do CMS passou a usar o pacote `console` e as mesmas políticas, com `--dir`, `--force`, `--update` e `--sqlite`. Gerado a partir do SQLite, do SQL Server 2025 e do MySQL 8.4.13, o `bake all tags` produziu os mesmos nove arquivos e o mesmo manifesto.

A referência usa Bake 3.8.1 numa cópia da aplicação CakePHP 5.4.5 com vendor próprio. Lá, `bake plugin Relatorios` cria e registra a estrutura do plugin e roda o `dump-autoload`. `bake command Report` gera o comando e o teste, `bin/cake report` executa e um `command.twig` local altera só o comando novo. Para a resposta `n` o arquivo editado é preservado; com `--force`, ele é sobrescrito. [Bake no CakePHP](https://book.cakephp.org/bake/3/en/index.html) · [Templates do Bake](https://book.cakephp.org/bake/3/en/development.html)

```powershell
.\scripts\validar-cms.ps1 -BakeApp -Bancos sqlserver
```

`comparar-artigos.py --bake-app` passou com CakePHP 5.4.5. Em Go, conferiu a pasta ocupada recusada, `go mod tidy`, `go vet` e `go test` no módulo gerado, `hello`, `report`, template local restrito ao comando novo, edição preservada sem opção e com `--update` e sobrescrita com `--force`. No CakePHP, conferiu `php -l` nos arquivos do plugin, o registro em `config/plugins.php`, o comando executável, o template local e as respostas `n` e `--force`. O teste Go `TestProjetoComandoTemplateLocalERegeneracao` repete o fluxo e verifica também a regravação, com `--update`, do teste que não foi editado. A comparação não depende do banco. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. [Gerador de projeto](../bake/project.go) · [Gravação e manifesto](../bake/write.go) · [Comandos do bake](../bake/cli.go) · [Testes](../bake/project_test.go)

## Construção de esquemas e evolução de migrations

O pacote [`schema`](../schema/schema.go) declara a tabela em Go e gera o DDL de cada banco, como o `$this->table()` do plugin Migrations. `Column` usa tipos abstratos (`Integer`, `BigInteger`, `String`, `Text`, `Boolean`, `Decimal`, `Date`, `DateTime`), e a tradução fica num só lugar. `Text` vira `NVARCHAR(MAX)` no SQL Server e `TEXT` no MySQL, e `Boolean` vira `BIT` e `TINYINT(1)`. `schema.ID()` é o `id` inteiro gerado pelo banco, o padrão do Cake. Nomes de índices e chaves estrangeiras são obrigatórios, para que a migração e a introspecção falem dos mesmos objetos nos três bancos.

```go
v4, err := schema.Migration(4, "indexar preço e acrescentar resumo", dialect,
    schema.AddIndex("volumes", schema.Index{Name: "volumes_price_idx", Columns: []string{"price"}}),
    schema.AddColumn("volumes", schema.Column{Name: "summary", Type: schema.Text, Null: true}),
)
```

Cada operação sabe se desfazer. `schema.Migration` monta o `Up` na ordem declarada e o `Down` com os inversos em ordem contrária, como o `change()` do Cake. `DropTable`, `DropColumn` e `DropIndex` recebem a definição completa para poderem recriar o objeto no `Down`. O resultado é um `migrate.Migration` comum, então o runner, o histórico e o bloqueio continuam os mesmos. O SQLite recusa já na montagem o que não sabe fazer: acrescentar coluna `NOT NULL` sem padrão e alterar chave estrangeira fora do `CreateTable`.

`schema.Inspect` lê a tabela no catálogo de cada banco (`pragma_*` no SQLite, `sys.*` no SQL Server, `information_schema` no MySQL) e devolve um `Table` igual ao declarado, como o `TableSchema` que o Cake lê pela `Collection`. Índices e chaves estrangeiras vêm em ordem de nome e a chave primária fica fora dos índices. O comando do CMS publica esse resultado em JSON:

```powershell
go -C examples/cms run ./cmd/migrate inspect volumes --sqlite notas.sqlite
go -C examples/cms run ./cmd/migrate resolve 4 --pending
.\scripts\validar-cms.ps1 -Migracoes
```

O [comando de migrations](../examples/cms/cmd/migrate/main.go) passou a usar o pacote `console`, com `up`, `down`, `status`, `inspect` e `resolve`. As [versões 3 e 4 do CMS](../examples/cms/migrations/shelves.go) criam estantes e volumes com tipos variados, índice simples e composto único, chave estrangeira com `ON DELETE CASCADE` e, depois, um índice de preço e uma coluna de texto. A referência declara as mesmas versões em [`CreateShelvesAndVolumes`](../reference/cakephp/config/Migrations/20260101000003_CreateShelvesAndVolumes.php) e [`IndexPriceAndAddSummary`](../reference/cakephp/config/Migrations/20260101000004_IndexPriceAndAddSummary.php), com `'id' => false` e o `id` explícito para fixar o tipo da chave.

Quando a reversão falha no meio, o resultado depende do banco. SQLite e SQL Server executam a versão numa transação: o passo que já tinha rodado é desfeito e a versão continua aplicada. No MySQL, cada DDL é confirmado na hora. O runner marca a versão antes de começar, e uma falha a deixa `interrompida`. Enquanto houver versão interrompida, `up` e `down` são recusados. Depois de conferir o esquema, `resolve <versão> --applied` ou `--pending` encerra a versão, papel do `migrations mark_migrated` do Cake. `resolve` recusa versão que não está interrompida.

`comparar-artigos.py --migracoes` passou com CakePHP 5.4.5 e cakephp/migrations 5.2.6 no SQL Server 2025 (17.0.5065.9, conexões de `vereda_teste_c61b9eeb5b7b`) e no MySQL 8.4.13 (`vereda_teste_43ac6b0b3bf0`). Para cada banco, criou duas bases vazias novas, uma para o runner Go e outra para o `bin/cake migrations`. Leu `notes`, `shelves` e `volumes` com a introspecção Go e exigiu esquemas idênticos e o mesmo histórico após migrar, após reverter a versão 4 e após reverter tudo. Também conferiu os tipos, os três índices e o `CASCADE` de `volumes`. Na reversão sabotada, o índice de preço foi removido por fora antes do `down`, e as duas ferramentas falharam:

| Banco | Vereda | CakePHP |
| --- | --- | --- |
| SQL Server | Versão 4 aplicada e `summary` presente: a transação desfez o primeiro passo. | Versão 4 aplicada e `summary` presente. |
| MySQL | Versão 4 `interrompida` e `summary` removida. `up` é recusado até `resolve 4 --pending`; depois, `up` recompõe o esquema completo. | Versão 4 aplicada e `summary` presente, porque o plugin tenta remover o índice antes da coluna. O histórico não registra a tentativa. |

Nos dois bancos, o Go voltou exatamente ao esquema da versão 3 depois da intervenção e reaplicou a versão 4 com o mesmo resultado do Cake. As bases de migração são removidas no fim da comparação. Os testes Go com SQLite em memória repetem a declaração, a introspecção e a reversão, a falha transacional no meio do `Down` e o encerramento de versão interrompida. Testes sem banco conferem o DDL dos três dialetos e as declarações inválidas. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. [Pacote schema](../schema) · [Introspecção](../schema/inspect.go) · [Testes de DDL](../schema/schema_test.go) · [Testes com SQLite](../examples/cms/migrations/shelves_test.go) · [Migrations no CakePHP](https://book.cakephp.org/migrations/5/en/index.html)

## Cache do catálogo entre processos

O pacote [`cache`](../cache/cache.go) separa a configuração do backend. Um `cache.Cache` tem nome, prefixo, duração e grupos, como cada entrada de `Cache::setConfig()`. O `Store` guarda bytes com prazo. `Memory` faz o papel do `ArrayEngine` e vale para um processo. `File` faz o papel do `FileEngine`: cada chave é um arquivo, gravado num temporário e renomeado, então vários processos dividem a mesma pasta sem ler um valor pela metade. Os dois backends aceitam um relógio injetável para os testes de expiração.

```go
catalog := &cache.Cache{Name: "catalog", Store: cache.File{Dir: dir}, Prefix: "cms_",
    Duration: time.Hour, Groups: []string{"articles"}}
rows, err := articles.Find().OrderByID().Cache(catalog, "catalog_all").All(ctx)
err = catalog.ClearGroup(ctx, "articles")
```

`Query.Cache` é o `$query->cache($key, $config)`: `All` procura a chave e só vai ao banco num miss. A chave identifica o resultado, então filtros diferentes precisam de chaves diferentes. O `beforeFind` continua rodando a cada chamada. `cache.Remember` serve a qualquer valor, como `Cache::remember()`, e não guarda o resultado quando a carga falha. Os valores são serializados com `encoding/gob`, o equivalente do `serialize()` do PHP. Por isso o slug e as datas do artigo, que ficam fora do JSON, voltam do cache.

Os grupos usam versões guardadas no próprio backend. Cada chave inclui a versão atual dos seus grupos, e `ClearGroup` grava uma versão nova. As chaves antigas deixam de ser encontradas sem varrer o backend, e outro processo vê a invalidação na próxima leitura. O `FileEngine` do Cake apaga os arquivos da pasta do grupo. `Registry.ClearGroup` invalida o grupo em todas as configurações que o declaram, como `Cache::clearGroup()` combinado com `Cache::groupConfigs()`. `cache.WithTrace` registra cada leitura com configuração, chave e acerto, para o diagnóstico de uma execução.

No CMS, [`data.CatalogCache`](../examples/cms/data/cache.go) monta a configuração `catalog`. Com `CMS_CACHE_DIR`, ela usa arquivos nessa pasta; sem a variável, cada processo usa memória. `CMS_CACHE_DURATION` define o prazo. A [Table de artigos](../examples/cms/model/table/articles.go) limpa o grupo `articles` no `AfterCommit` da criação, da edição e da exclusão, como o `afterSaveCommit` e o `afterDeleteCommit` da [Table CakePHP](../reference/cakephp/src/Model/Table/ArticlesTable.php). Um rollback não chega ao `AfterCommit`, então o resultado guardado, que continua válido, é preservado. `catalog list --cached` lê pelo cache e informa `hit` ou `miss` na saída de erro. A [referência](../reference/cakephp/src/Command/CatalogListCommand.php) faz o mesmo com `Cache::read()` e `$query->cache()`, e a configuração fica no [`app_local.php`](../reference/cakephp/config/app_local.php). [Cache no CakePHP](https://book.cakephp.org/5.x/core-libraries/caching.html)

```powershell
$env:CMS_CACHE_DIR = "$env:TEMP\cms-cache"
go -C examples/cms run ./cmd/cms catalog list all --cached
go -C examples/cms run ./cmd/cms catalog list all --cached
.\scripts\validar-cms.ps1 -Comparar '--cache'
```

`comparar-artigos.py --cache` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9, `vereda_teste_f45c483fffe5`) e no MySQL 8.4.13 (`vereda_teste_c5441a7de3d0`). Cada aplicação usou a própria pasta de cache, dividida entre o servidor HTTP e o console, com duração de 3 segundos. Cada leitura foi um processo de console novo. A sequência conferiu miss e depois hit para `all` e `lia`. A criação de um artigo pelo servidor invalidou as duas chaves, e as duas voltaram com o artigo novo. Um título repetido respondeu 422, a transação foi desfeita e a leitura seguinte foi hit. A exclusão pelo servidor invalidou de novo, e depois de 4,5 segundos a chave expirou. No MySQL, a regressão `--catalogo --timestamp --crud` passou na mesma execução. `--console` passou no SQL Server.

Os testes Go cobrem miss, hit, expiração por relógio e invalidação de grupo nos dois backends, além da preservação de outra configuração e da recusa de chaves inválidas. O teste com processos filhos usa a mesma pasta em execuções separadas: o segundo processo acerta, um terceiro invalida o grupo e o quarto erra. No CMS, o teste com SQLite segue criação, rollback, edição, exclusão e expiração. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. [Pacote cache](../cache) · [Testes](../cache/cache_test.go) · [Teste do CMS](../examples/cms/catalog_cache_test.go)

## Locks nomeados entre processos

O pacote [`lock`](../lock/lock.go) segue o `Cake\Lock` do CakePHP 5.4. `Locker` é uma configuração com backend, prefixo, prazo padrão e intervalo entre tentativas. `Acquire` tenta uma vez e devolve `nil` quando outro titular tem o recurso, como `Lock::acquire()`. `AcquireWait` tenta até o limite, como `Lock::acquireBlocking()`, e `Synchronized` executa uma função com o lock e o libera no fim, mesmo com erro. Cada aquisição recebe um token aleatório. `Release` e `Refresh` só funcionam com o token do titular e dentro do prazo. Depois da expiração, outro processo pode adquirir o recurso, e o titular anterior recebe `false` ao renovar ou liberar. `Claim` reconstrói o lock a partir do token, para outro processo liberar ou renovar.

```go
locks := &lock.Locker{Engine: lock.SQL{DB: db, Dialect: migrate.SQLServer}, Prefix: "cms_"}
acquired, err := locks.AcquireWait(ctx, "relatorio", 30*time.Second, 10*time.Second)
if acquired != nil {
    if kept, _ := acquired.Refresh(ctx, 0); kept {
        // trabalho protegido
    }
    acquired.Release(ctx)
}
```

`Memory` serve a um só processo e aceita relógio injetável. `lock.SQL` guarda os locks na tabela `vereda_locks` do banco da aplicação, com o nome como chave primária, o token e o prazo em milissegundos. A aquisição remove a linha vencida e insere a nova só se o nome estiver livre. Numa disputa simultânea, a chave primária recusa o segundo processo. `CreateTable` cria a tabela nos três dialetos, e o CMS a recebe na migração 011. O núcleo do CakePHP traz engines de arquivo, Redis e Memcached. O `FileLockEngine` usa `flock` e só descarta um lock vencido pela data do arquivo, enquanto o titular mantém o arquivo aberto. A referência usa então uma [`DatabaseLockEngine`](../reference/cakephp/src/Lock/Engine/DatabaseLockEngine.php) com o mesmo SQL e a configura em [`Application::bootstrap()`](../reference/cakephp/src/Application.php). [API Cake\Lock](https://api.cakephp.org/5.4/namespace-Cake.Lock.html)

O console do CMS ganhou [`lock hold`, `lock status` e `lock release`](../examples/cms/cmd/cms/lock.go). `lock hold` adquire, espera `--hold` segundos e confere a posse com `Refresh` antes do trabalho protegido. Se o lock foi perdido, escreve `lost` e não grava nada. Os comandos da referência ([`LockHoldCommand`](../reference/cakephp/src/Command/LockHoldCommand.php), [`LockStatusCommand`](../reference/cakephp/src/Command/LockStatusCommand.php) e [`LockReleaseCommand`](../reference/cakephp/src/Command/LockReleaseCommand.php)) têm as mesmas opções e a mesma saída.

```powershell
go -C examples/cms run ./cmd/cms lock hold relatorio --ttl 30 --hold 5 --work trabalho.txt
go -C examples/cms run ./cmd/cms lock status relatorio
.\scripts\validar-cms.ps1 -Locks
```

`comparar-artigos.py --locks` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9, `vereda_teste_f78561c78c90`) e no MySQL 8.4.13 (`vereda_teste_6055dc27bced`). Para cada aplicação, os processos de console disputaram o mesmo recurso. Com um titular segurando o lock, o concorrente recebeu `busy`, um token alheio não liberou e o estado ficou `locked`. O titular gravou o trabalho e liberou, e a segunda liberação com o mesmo token foi recusada. Uma espera de 1 segundo desistiu antes da liberação, e uma espera de 15 segundos adquiriu depois dela, com o trabalho gravado na ordem dos titulares. Com prazo de 2 segundos, o lock venceu, outro processo o adquiriu, e o titular anterior escreveu `lost` e `release refused` sem gravar o trabalho. A aquisição nova continuou `locked`. Por fim, o CakePHP recebeu `busy` diante de um lock do Go e o liberou com o token do Go, porque as duas aplicações dividem a tabela e o prefixo. Na mesma execução do MySQL, `--console` passou.

Os testes Go cobrem titular, token alheio, expiração, renovação perdida e liberação recusada com relógio controlado, espera com limite, cancelamento do contexto, `Synchronized` com oito goroutines e `ForceRelease`. No CMS, o backend SQL repete o fluxo com SQLite em arquivo, e quatro processos filhos disputam o mesmo lock: só um adquire e grava. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. [Pacote lock](../lock) · [Testes](../lock/lock_test.go) · [Testes do CMS](../examples/cms/lock_test.go)

## Logs correlacionados por requisição

O pacote [`logging`](../logging/logging.go) usa o `log/slog` da biblioteca padrão e acrescenta o que o `Log::setConfig()` do CakePHP faz com `levels` e `scopes`. Cada `Destination` tem um `slog.Handler`, os níveis aceitos e os canais aceitos. `Router` é o `slog.Handler` que entrega cada registro aos destinos certos. Um destino sem canais recebe só registros sem canal, como `'scopes' => null` no Cake, e `logging.Channel(logger, "audit")` faz o papel de `Log::info($msg, ['scope' => 'audit'])`. Antes de entregar o registro, o `Router` acrescenta o `request_id` guardado no contexto e mascara credenciais: atributos com nomes como `password`, `token`, `secret`, `api_key` ou `dsn`, senhas em URLs (`usuario:senha@host`) e pares `token=...` em textos livres e erros. `logging.Secret` esconde um valor qualquer.

```go
logger := logging.New(
    logging.Destination{Name: "error", Handler: errorFile, Levels: []slog.Level{slog.LevelWarn, slog.LevelError}},
    logging.Destination{Name: "queries", Handler: queriesFile, Channels: []string{orm.QueriesChannel}},
)
db = orm.LogQueries(db, logger)                 // como 'log' => true na conexão do Cake
handler = logging.Requests(logger)(handler)     // request_id novo, cabeçalho X-Request-ID e linha da requisição
logging.Channel(logger, "audit").InfoContext(ctx, "consulta", "q", q, "token", token) // token=xxxxx
```

`logging.Requests` gera um identificador por requisição, ignora o `X-Request-ID` enviado pelo cliente, devolve o identificador no cabeçalho e o guarda no contexto. O [`web.ErrorHandler`](../web/error_handler.go) reaproveita esse identificador, então a falha registrada pelo tratador de erros e a linha da requisição têm o mesmo valor. `orm.LogQueries` embrulha o `Queryer` e registra cada comando em debug no canal `queries`, com o SQL, a quantidade de parâmetros e a duração, sem os valores. As transações abertas por ele continuam registrando. `logging.File` abre um arquivo em modo de acréscimo para um destino.

No CMS, [`CMS_LOG_DIR`](../examples/cms/main.go) liga cinco arquivos: `debug.log` e `error.log` para registros sem canal, divididos por nível, e `queries.log`, `request.log` e `audit.log` para os canais. O cenário [`/diagnostics/logging`](../examples/cms/routes_diagnostics.go) consulta artigos pelo título, registra um evento de auditoria com o token recebido e falha com 503. A referência faz o mesmo com um [`CorrelatedFileLog`](../reference/cakephp/src/Log/Engine/CorrelatedFileLog.php) derivado do `FileLog`, o identificador guardado pelo [`RequestDiagnosticsMiddleware`](../reference/cakephp/src/Middleware/RequestDiagnosticsMiddleware.php), o [`DiagnosticsController`](../reference/cakephp/src/Controller/DiagnosticsController.php) e a configuração `Log` em [`app_local.php`](../reference/cakephp/config/app_local.php), com o escopo `cake.database.queries` do `QueryLogger` para o SQL. [Logging no CakePHP 5](https://book.cakephp.org/5/en/core-libraries/logging.html)

```powershell
$env:CMS_LOG_DIR = "$PWD\logs"; $env:VEREDA_HTTP_DIAGNOSTICS = '1'
go -C examples/cms run .
.\scripts\validar-cms.ps1 -Comparar '--logs','--diagnosticos-http'
```

`comparar-artigos.py --logs` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9, `vereda_teste_92afcd560071`) e no MySQL 8.4.13 (`vereda_teste_6022017cd2d0`). Para cada aplicação, uma requisição a `/diagnostics/logging` com um token aleatório na query string recebeu 503 com `{"error":"Erro interno"}` e um `X-Request-ID`. O comparador leu só as linhas novas de cada arquivo. O mesmo identificador apareceu uma vez por linha na requisição (info, status 503, `token=xxxxx`), no erro (nível error), na consulta `LIKE` (debug, no arquivo de SQL) e no evento de auditoria (`q=pauta`, `token=xxxxx`, `results=1`). O arquivo de erros não recebeu nada abaixo de warning, o de depuração não recebeu registros com canal, e o token não apareceu em nenhum arquivo. Na mesma execução, `--diagnosticos-http` continuou passando com os logs ligados. Há duas diferenças de formato. O Go escreve linhas `chave=valor` do `slog.TextHandler` com horário local, enquanto o Cake escreve `data nível: mensagem` em UTC. O Go também registra a duração da requisição.

Os testes do pacote cobrem a distribuição por nível e canal, o identificador forjado pelo cliente, atributos herdados de `With` e grupos, a máscara em atributos, erros, URLs e textos, o destino em arquivo e `Enabled`. O teste do CMS repete o cenário com SQLite e confere uma linha com o mesmo identificador em cada arquivo. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. [Pacote logging](../logging) · [Testes](../logging/logging_test.go) · [Teste do CMS](../examples/cms/logging_test.go)

## E-mail com templates, anexos e SMTP de laboratório

O pacote [`mailer`](../mailer/message.go) segue o `Cake\Mailer` do CakePHP 5.4. `Message` corresponde ao `Cake\Mailer\Message`: remetente, `ReplyTo`, `To`, `Cc`, `Bcc`, assunto, cabeçalhos adicionais, texto, HTML e anexos. `Bytes` monta a mensagem MIME. Com texto e HTML, as partes ficam em `multipart/alternative`. Os anexos levam a mensagem para `multipart/mixed`, e um anexo com `ContentID` fica embutido em `multipart/related`, ao lado do HTML. O assunto e os nomes com acentos são codificados, e o `Bcc` só entra no envelope. `Validate` recusa quebras de linha em cabeçalhos e endereços, cabeçalhos que a própria mensagem define e endereços inválidos. Essa é a proteção contra injeção de cabeçalhos que o Cake faz ao montar a mensagem.

`Mailer` é o perfil, como a configuração `Email` do Cake: transporte, remetente, respostas, cabeçalhos padrão e templates. `Templates` lê a mesma estrutura de pastas do Cake, `email/text/<nome>.txt` e `email/html/<nome>.html`, com layouts em `layout/email/...`, e o layout insere a mensagem com `{{template "content" .}}`. O texto usa `text/template` e o HTML usa `html/template`, que escapa os valores como o `h()` do Cake. `Send` completa `Date` e `Message-ID` e entrega pelo transporte.

```go
profile := &mailer.Mailer{
    Transport: mailer.SMTP{Addr: "smtp.example.org:587", Username: "cms", Password: senha, RequireTLS: true},
    From:      mailer.Addr("cms@example.org", "Vereda CMS"),
    Templates: &mailer.Templates{FS: templates},
    Layout:    "digest",
}
msg := profile.New()
msg.To = []mailer.Address{mailer.Addr("lia@example.org", "Lia Souza")}
msg.Subject = "Resumo do catálogo"
profile.Render(msg, "digest", dados)
msg.Attach("catalogo.tsv", "text/tab-separated-values", lista)
err := profile.Send(ctx, msg) // *mailer.RecipientError quando o servidor recusa um destinatário
```

Há três transportes. `SMTP` corresponde ao `SmtpTransport`: usa STARTTLS quando o servidor oferece, exige TLS com `RequireTLS`, autentica com AUTH PLAIN e respeita o contexto e o prazo. `Memory` guarda as mensagens para testes, como o transporte do `EmailTrait`, e falha com `Err` quando o teste quer simular erro. `Debug` escreve a mensagem sem entregá-la, como o `DebugTransport`. `mailer.Parse` lê a mensagem entregue de volta, com endereços, assunto, partes e anexos decodificados. O pacote [`smtptest`](../mailer/smtptest/server.go) traz um servidor SMTP de laboratório que guarda o envelope e a mensagem, desfaz o dot-stuffing e recusa com 550 os destinatários escolhidos.

No CMS, o comando [`mail digest`](../examples/cms/cmd/cms/mail.go) envia o resumo do catálogo montado por [`mail.Digest`](../examples/cms/mail/digest.go). Com `CMS_SMTP_ADDR`, a entrega vai por SMTP. Sem ela, a mensagem sai na tela pelo transporte de debug. A referência tem o [`CatalogMailer`](../reference/cakephp/src/Mailer/CatalogMailer.php), os [templates](../reference/cakephp/templates/email/text/digest.php) e [layouts](../reference/cakephp/templates/layout/email/html/digest.php) de mesmo nome, o [`MailDigestCommand`](../reference/cakephp/src/Command/MailDigestCommand.php) e o `EmailTransport` escolhido em [`app_local.php`](../reference/cakephp/config/app_local.php). O laboratório roda com [`cmd/smtplab`](../examples/cms/cmd/smtplab/main.go), que grava cada entrega num `.eml` e no envelope em `.json`. [Mailer no CakePHP 5](https://book.cakephp.org/5/en/core-libraries/email.html)

```powershell
go -C examples/cms run ./cmd/smtplab --dir entregas
$env:CMS_SMTP_ADDR = '127.0.0.1:<porta>'
go -C examples/cms run ./cmd/cms mail digest lia@example.org --name 'Lia Souza' --cc rui@example.org
.\scripts\validar-cms.ps1 -Mailer
```

`comparar-artigos.py --mailer` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9, `vereda_teste_fdb0969a46db`) e no MySQL 8.4.13 (`vereda_teste_450f27ca2621`). Os dois consoles enviaram o resumo ao mesmo servidor de laboratório, com `To`, `Cc` e `Bcc`. O envelope teve os três destinatários na mesma ordem, e nenhum cabeçalho expôs o `Bcc`. Remetente, `Reply-To`, `To`, `Cc`, assunto decodificado, `X-Vereda-Digest`, `Message-ID` e `Date` conferiram. A estrutura foi `multipart/mixed` com `multipart/alternative` (texto e HTML) e o anexo `catalogo.tsv`. O texto conferiu linha a linha, o HTML conferiu com os espaços normalizados, e o anexo teve os mesmos bytes, com os três artigos da base. Um destinatário recusado com 550 terminou os dois comandos com código 1, e nada foi entregue. Na mesma execução do MySQL, `--console` passou. Há uma diferença de codificação. O Go envia texto e HTML em quoted-printable e o assunto em Q, enquanto o Cake usa 8bit e Base64 no assunto. Os dois formatos são válidos, e a comparação decodifica as partes.

Os testes Go cobrem a composição com layout e escape, a ida e volta por `Parse` com anexo comum e embutido, a mensagem só de texto e só de HTML, as recusas de `Validate`, a falha do transporte de teste, o transporte de debug e a entrega pelo `smtptest` com dot-stuffing, recusa 550 como `RecipientError`, contexto cancelado e `RequireTLS`. No CMS, `mail digest` entrega ao `smtptest` com SQLite, e a recusa volta como erro do comando. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. [Pacote mailer](../mailer) · [Testes](../mailer/mailer_test.go) · [Teste do CMS](../examples/cms/cmd/cms/mail_test.go)

## Comandos de manutenção: rotas, cache, esquema e traduções

O pacote [`command`](../command/command.go) faz o papel dos comandos do `Cake\Command`. Cada função registra um grupo no `console.Program` da aplicação e recebe o que precisa por uma função chamada só na execução. Assim, `help` e `completion` não montam a aplicação inteira.

| Comando Go | CakePHP | O que faz |
| --- | --- | --- |
| `routes list [--prefix admin:] [--sort]` | `routes` | Lista as rotas com nome, com modelo de URI, host, destino e método |
| `routes check <url> [--method]` | `routes check` | Mostra a rota que atende o endereço e os parâmetros |
| `cache list`, `cache clear <nome>`, `cache clear_all` | iguais | Lista e limpa configurações do `cache.Registry` |
| `cache clear_group <grupo> [config]` | igual | Invalida um grupo em todas as configurações ou numa só |
| `schema_cache build [tabela] [--verbose]`, `schema_cache clear [tabela]` | iguais, com `-v` | Grava e remove a introspecção das tabelas no cache |
| `i18n extract --paths --output [--overwrite]` | `i18n extract` | Gera um `.pot` por domínio a partir do código |

O console Go não deixa um nome ser comando e grupo ao mesmo tempo, então a listagem de rotas é `routes list`. O identificador de comandos passou a aceitar sublinhado, para os nomes do Cake como `clear_all` e `schema_cache`. Nome de cache, grupo, tabela ou pasta inexistente termina com código 1 e a mensagem no erro padrão. Erros de uso, como faltar o endereço em `routes check`, terminam com código 2.

As peças de cada comando ficam nos pacotes do framework. `web.Routes(mux)` lista as rotas com nome registradas num `ServeMux` por todos os Routers e escopos, como `Router::routes()`. O registro guarda só dados, sem handlers, numa tabela ligada ao `ServeMux` por um ponteiro fraco (`weak`), e não mantém o `ServeMux` vivo. `web.MatchRoute` pergunta ao próprio `ServeMux` qual padrão atende o método e o endereço, separa as variantes por extensão e devolve os parâmetros. `schema.Tables` lista as tabelas da base, e `schema.Cached` guarda a introspecção num `cache.Cache`, como o `_cake_model_`, com chaves `<conexão>_<tabela>`. No pacote `i18n`, `Extract` lê o código Go com `go/parser` e reconhece `Text(domínio, msgid)`, `Count(domínio, chave, n)` e `Plural(domínio, singular, plural, n)` com textos literais, em arquivos que importam o pacote. Testes, `testdata` e `vendor` ficam de fora. `ParsePO` e `File.WriteTo` leem e gravam `.po` e `.pot`, e `Catalog.AddFile` carrega as traduções preenchidas no catálogo, com contexto em `msgctxt` e as formas de plural mapeadas para as categorias do CLDR. `Translator.Plural` segue o `__dn()` do Cake: a chave é o singular e, sem tradução, vale o singular para 1 e o plural para os demais números. O resumo editorial do CMS passou a usar essa forma, com o msgid `%d article`.

```go
app := console.New("cms")
command.Routes(app, func() ([]*http.ServeMux, error) { _, muxes, err := buildApp(db, dialeto, false, logger); return muxes, err })
command.Cache(app, caches)                // catalog e _vereda_model_
command.SchemaCache(app, abrirEsquema)    // schema.Cached com a conexão da aplicação
command.I18nExtract(app)
```

No CMS, o [binário do servidor](../examples/cms/main.go) executa o [console de manutenção](../examples/cms/maintenance.go) quando recebe argumentos, como `bin/cake`. `buildApp` devolve os dois `ServeMux` da aplicação na ordem do despacho. O público vem antes, com diagnóstico, portal e políticas HTTP, e encaminha o restante ao principal. `routes check` tenta cada um na ordem. A referência CakePHP usa os comandos do próprio framework, sem código novo. [Comandos do CakePHP 5](https://book.cakephp.org/5/en/console-commands.html)

```powershell
go -C examples/cms run . routes list --prefix admin: --sort
go -C examples/cms run . routes check /admin/articles/primeira-pauta
go -C examples/cms run . cache clear_group articles catalog
go -C examples/cms run . schema_cache build --verbose
go -C examples/cms run . i18n extract --paths . --output locales
.\scripts\validar-cms.ps1 -Manutencao
```

`comparar-artigos.py --manutencao` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9, `vereda_teste_6c102cd989c9`) e no MySQL 8.4.13 (`vereda_teste_a8898dbdde32`). As três rotas com nome do escopo `admin:` e as três do escopo `api:` tiveram o mesmo nome, modelo de URI e método nas duas aplicações. `routes check` reconheceu `admin:articles:view`, `api:articles:tags:view` e `api:articles:view` com os mesmos parâmetros. Um endereço sem rota terminou o Go com código 1. O Cake, com as rotas de fallback, sempre encontra uma rota, então esse caso não tem par. No cache, o efeito de cada comando apareceu no catálogo em cache do console: `miss` e `hit`, depois `clear_group articles catalog` e de novo `miss` e `hit`, depois `clear catalog` e `miss`. Configuração e grupo inexistentes terminaram com código 1 nas duas. `schema_cache build` gravou as mesmas tabelas da base (9 no SQL Server e 10 no MySQL) e o mesmo número de arquivos, e `clear` removeu todos. A extração partiu de cópias do código do resumo editorial e gerou o mesmo `editorial.pot` com `title`, `calendar` e o plural `%d article`/`%d articles`. Depois de uma mensagem nova na cópia, a resposta `n` manteve o arquivo nas duas aplicações, e `--overwrite` o regravou com a mensagem nova. Uma pasta inexistente terminou o Go com código 1.

Os testes Go cobrem a tabela de rotas com escopos, prefixos, base, host, extensões e restrições, a conferência por método e a ausência de rota; os comandos de rotas com dois `ServeMux` e a ajuda sem montar a aplicação; os quatro comandos de cache e seus erros; a extração com referências, aspas, quebras de linha, plural e exclusões; a ida e volta de `.pot`; e o carregamento de `.po` com continuação de linhas, contexto, plural e entradas obsoletas. No CMS, o console de manutenção lista o escopo `admin:`, confere rotas dos dois `ServeMux`, grava e limpa o cache de esquema em arquivos com SQLite e extrai o `editorial.pot` do próprio código. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. [Pacote command](../command) · [Testes](../command/command_test.go) · [Teste do CMS](../examples/cms/maintenance_test.go)

## Fila de jobs com tentativas e workers concorrentes

O pacote [`queue`](../queue/queue.go) faz o papel do plugin `cakephp/queue`. `Client.Push` grava o job com o nome, o payload em JSON, a fila, o atraso e o limite de tentativas, como `QueueManager::push()` com `delay` e `attempts`. O `Worker` reserva um job disponível, chama o `Handler` registrado com o nome do job e grava o desfecho. Sucesso confirma o job. Um erro devolve o job à fila depois de `RetryDelay`, enquanto houver tentativas. Um erro que envolve `queue.ErrReject` falha o job na hora, como `Processor::REJECT`. Um job sem handler e um `panic` também viram erro. `queue.Handle` adapta uma função que recebe o payload já tipado, como o `Message` do plugin.

```go
jobs := queue.Client{Backend: queue.SQL{DB: db, Dialect: migrate.MySQL}}
id, err := jobs.Push(ctx, "journal.append", entrada, queue.Options{Delay: time.Minute, MaxAttempts: 3})

worker := &queue.Worker{Backend: jobs.Backend, Name: "w1", RetryDelay: 30 * time.Second,
	Handlers: map[string]queue.Handler{"journal.append": queue.Handle(func(ctx context.Context, e entrada, job queue.Job) error {
		return gravar(e) // erro: nova tentativa; fmt.Errorf("%w: ...", queue.ErrReject): falha sem nova tentativa
	})}}
err = worker.Run(ctx, queue.Limits{MaxJobs: 100, MaxRuntime: time.Minute}, nil)
```

Cada reserva tem um token e um prazo (`Lease`). Só o token da reserva confirma, devolve ou falha o job. Se o prazo vence durante a execução, outro worker pode retomar o job, e o primeiro recebe o desfecho `lost`, sem gravar nada. A execução fica "ao menos uma vez", como nos transportes do Enqueue. Um job retomado depois de esgotar as tentativas vira falha com o erro `reserva expirada sem confirmação`. `Run` segue `--max-jobs` e `--max-runtime` do worker do Cake. Sem nenhum dos dois, o worker para quando a fila não tem job disponível. `Failed`, `Requeue` e `PurgeFailed` fazem o papel da tabela `queue_failed_jobs` e dos comandos `requeue` e `purge_failed` do plugin. Aqui o job falhado fica na própria tabela, com o último erro, e o requeue zera as tentativas.

O backend `SQL` usa a tabela `vereda_jobs` nos três bancos, com `CreateTable` ou com as migrações do CMS. A reserva lê até cinco candidatos sem lock e marca cada um com um `UPDATE` condicional pela chave primária, que repete as condições de disponibilidade. Só um worker vê a linha afetada, sem `SKIP LOCKED` e sem transação longa. A primeira versão marcava as reservas vencidas com um `UPDATE` por faixa do índice. No MySQL, esse `UPDATE` tomou locks de intervalo e causou deadlock entre dois workers. Atualizar só pela chave primária eliminou o problema, e um deadlock que ainda ocorra repete a reserva. Os instantes são milissegundos Unix do relógio da aplicação, injetável em `Client.Now` e `Worker.Now`. O backend `Memory` serve a testes e filas locais. O pacote [`queuetest`](../queue/queuetest/queuetest.go) confere qualquer backend com o mesmo contrato: atraso, nova tentativa com espera, falha esgotada, recusa, `panic`, requeue, purge, reserva vencida e reserva perdida, e workers em goroutines sem job repetido.

No CMS, a [migração `012_jobs.sql`](../examples/cms/data/sqlserver/012_jobs.sql) cria a tabela, e `data.Connection.Jobs()` devolve o backend. O [console](../examples/cms/cmd/cms/queue.go) traz os comandos e o job `journal.append`, que acrescenta `label worker` a um arquivo depois de `pause_ms` e falha de propósito até a tentativa `fail`.

| Comando Go | Saída |
| --- | --- |
| `queue push <job> [--payload] [--queue] [--delay s] [--attempts n]` | `pushed <id>` |
| `queue worker [--queue] [--name] [--max-jobs] [--max-runtime s] [--sleep ms] [--retry-delay s] [--lease s]` | uma linha por job: `acked`, `retry`, `failed` ou `lost`, com id, job e tentativa |
| `queue status <id>` | `<estado> attempts=n/max` |
| `queue failed [--queue]` | id, job, tentativas e último erro de cada falha |
| `queue requeue <id>` | `requeued <id>`; job inexistente ou que não falhou termina com código 1 |
| `queue purge_failed [--queue]` | `purged <n>` |

O CakePHP 5.4.5 do laboratório não traz o `cakephp/queue`, que depende dos transportes do Enqueue. A referência leva o mesmo contrato ao banco da aplicação, como a `DatabaseLockEngine` da etapa 31. A [`DatabaseQueue`](../reference/cakephp/src/Queue/DatabaseQueue.php) usa as mesmas instruções SQL na mesma tabela, o [`Worker`](../reference/cakephp/src/Queue/Worker.php) segue o processador do plugin, o [`JournalAppendJob`](../reference/cakephp/src/Job/JournalAppendJob.php) implementa um `JobInterface` com `execute()`, e os comandos `Queue*Command` têm os mesmos nomes, opções e saídas. [cakephp/queue](https://book.cakephp.org/queue/2/en/index.html)

```powershell
go -C examples/cms run ./cmd/cms queue push journal.append --payload '{\"file\":\"diario.txt\",\"label\":\"a\"}' --delay 60
go -C examples/cms run ./cmd/cms queue worker --max-runtime 120 --retry-delay 30
.\scripts\validar-cms.ps1 -Fila
```

`comparar-artigos.py --fila` passou com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9, `vereda_teste_838ae80471f0`) e no MySQL 8.4.13 (`vereda_teste_20a825b6d868`). Cada aplicação passou pelos mesmos cenários. Um job com atraso de 3 s não rodou antes do horário, ficou `pending attempts=0/3` e foi confirmado depois. Um job que falha na primeira tentativa voltou à fila e só foi confirmado na segunda, depois da espera de 2 s. Um job com duas tentativas falhou nas duas, apareceu em `queue failed` com o último erro e voltou com `requeue` e tentativas zeradas. `requeue` de um job concluído e `status` de um job inexistente terminaram com código 1. Um job sem handler falhou na primeira tentativa com o erro de recusa, e `purge_failed` removeu as duas falhas. Com reserva de 1 s, um segundo worker retomou um job de 6 s e o confirmou na tentativa 2, e o primeiro worker terminou com `lost`. Dois workers da mesma aplicação dividiram 12 jobs sem repetir nenhum (6 e 6). Depois, as aplicações trocaram de papel. O Go enfileirou e o CakePHP executou, e o contrário também, com os mesmos estados, erros e saídas. Por fim, um worker Go e um CakePHP disputaram 12 jobs na mesma fila sem repetição (7 e 5 no SQL Server, 6 e 6 no MySQL). A primeira rodada no MySQL terminou em deadlock (erro 1213) com dois workers Go, o que levou à reserva pela chave primária descrita acima.

Os testes Go rodam o contrato no backend em memória e no SQL com SQLite em arquivo, com 8 workers em memória e 4 no SQLite em goroutines. Também cobrem os limites do `Run` e o cancelamento pelo contexto. No CMS, um teste percorre os comandos com atraso, nova tentativa, falha esgotada, erros de uso, requeue, job sem handler e purge. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. [Pacote queue](../queue) · [Contrato](../queue/queuetest/queuetest.go) · [Teste do console](../examples/cms/cmd/cms/queue_test.go)

## Diagnóstico por requisição

Com `VEREDA_HTTP_DIAGNOSTICS=1`, `GET /diagnostics/profile?article=10` mostra a rota, a action, o ID correlacionado com `X-Request-ID`, a duração da ação, a consulta parametrizada e as leituras do cache. Os IDs 10 e 20 são da fixture do CMS. Cada requisição tem seu próprio coletor e usa um cache temporário em memória para reproduzir uma falta seguida de um acerto.

O pacote Go `diagnostics` mede `QueryContext` até a abertura do cursor e registra o SQL entregue ao driver, sem argumentos de bind. `cache.WithTrace` registra as leituras no contexto da operação. No CakePHP 5.4.5, a rota equivalente usa a conexão do ORM e `ArrayEngine`. A inspeção segue a ideia dos painéis de requisições, consultas e tempo do DebugKit. A resposta usa `Cache-Control: private, no-store` e a rota responde 404 com o diagnóstico desligado. [DebugKit](https://book.cakephp.org/debugkit/5/)

```powershell
python scripts/comparar-artigos.py --perfil-http on --detalhe
# Reinicie os dois servidores com VEREDA_HTTP_DIAGNOSTICS=0.
python scripts/comparar-artigos.py --perfil-http off --detalhe
```

[Coletor SQL](../diagnostics/trace.go) · [Rota do CMS](../examples/cms/routes_profile.go) · [Teste concorrente](../examples/cms/profile_test.go)

`comparar-artigos.py --perfil-http on --detalhe` e `--perfil-http off --detalhe` passaram com CakePHP 5.4.5 no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. Com o recurso habilitado, dois pedidos concorrentes receberam identificadores distintos, uma consulta cada e resultados de cache associados à própria requisição. Com o recurso desabilitado, ambos receberam 404 sem relatório. O teste do CMS repetiu esses casos em SQLite.

## Pesquisa e reindexação no Elasticsearch

O pacote `search` usa o cliente HTTP do Vereda e um tipo de documento por índice. O CMS mapeia `title` como texto e `id` e `user_id` como números. O console grava e remove documentos por ID, pesquisa por título, filtra pelo autor e ordena por ID. A paginação devolve total exato, inclusive com a página vazia. A realização do comando depende de uma resposta completa do Elasticsearch.

O comando `rebuild` lê os artigos do banco, cria um índice físico de nome novo e atualiza sua visibilidade antes de publicar o alias. A troca ocorre em uma chamada ao Elasticsearch. O índice anterior permanece disponível e é possível repetir a operação com outro nome físico a partir dos mesmos dados. A referência CakePHP 5.4.5 usa `Cake\Http\Client` para exercitar a mesma API e o ORM do Cake para ler a fixture. [API de aliases](https://www.elastic.co/docs/api/doc/elasticsearch/operation/operation-indices-update-aliases) · [API de busca](https://www.elastic.co/docs/api/doc/elasticsearch/operation/operation-search) · [Plugin Elasticsearch para CakePHP](https://book.cakephp.org/elasticsearch/5/)

```powershell
.\scripts\elasticsearch-local.ps1
$env:CMS_ELASTICSEARCH_ALIAS = 'vereda-catalogo-local'
$index = 'vereda-catalogo-' + ([guid]::NewGuid().ToString('N').Substring(0, 12))
go -C examples/cms run ./cmd/cms search catalog rebuild --index $index
go -C examples/cms run ./cmd/cms search catalog find --query pauta --user 7
```

O nó de laboratório 9.2.3 atende apenas no loopback, na porta 19200. Execute `.\scripts\validar-cms.ps1 -Elasticsearch` para repetir a comparação nos dois bancos. Também é possível chamar `comparar-artigos.py --elasticsearch http://127.0.0.1:19200 --console-go <binário-do-CMS> --console-cake <pasta-cake>` com os consoles configurados para a mesma base fictícia. O comparador cria e remove somente os índices físicos que nomeou para a rodada.

[Cliente e índice em Go](../search/elasticsearch.go) · [Comando Go](../examples/cms/cmd/cms/search.go) · [Comando CakePHP](../reference/cakephp/src/Command/SearchCatalogCommand.php)

A comparação com CakePHP 5.4.5 passou no Elasticsearch 9.2.3 usando as mesmas fixtures no SQL Server 2025 (17.0.5065.9) e no MySQL 8.4.13. Conferiu o mapeamento publicado, criação, edição, remoção, filtro, ordenação, paginação e total exato. A tentativa de reaproveitar um nome físico falhou e preservou a busca pelo alias anterior. Uma reindexação com nome novo voltou a produzir a fixture original, e um endpoint indisponível resultou em erro. Os testes Go exercitaram consultas parciais, ordem da publicação, falha antes da troca de alias e a leitura do SQLite em memória. `go test` e `go vet` passaram nos três módulos.

## Compatibilidade em módulo Go independente

O [verificador do módulo](../scripts/validar-modulo.py) empacota um commit Git como uma pseudoversão, disponibiliza o arquivo em um proxy Go local e cria um consumidor em diretório temporário fora do repositório. O consumidor usa um cache de módulos novo, ignora workspaces e verifica, pelo Go, a versão resolvida e a ausência de `replace`. O proxy local atende o Vereda, e as demais dependências seguem para o proxy público com verificação de checksum. [Referência de módulos Go](https://go.dev/ref/mod#module-proxy)

Os [testes do consumidor](../testdata/compatibility/compatibility_test.go) abrem um SQLite em memória e exercitam uma aplicação com plugin, serviço, rota REST nomeada, associação `Contain`, cache, evento pós-commit e inspeção pelo console. Também verificam tema de view com escape de HTML, migração reversível, diagnóstico de consulta e uso de lock, fila, logger, e-mail e cliente Elasticsearch. O verificador instala a CLI com `go install <pacote>@<pseudoversão>`, confere a informação de build e usa esse binário para gerar e testar uma segunda aplicação independente.

```powershell
python scripts/validar-modulo.py
python scripts/validar-modulo.py --audit-only
```

A auditoria cruzou os 37 casos anteriores com seus critérios e seções de evidência. O verificador confirma os IDs, a ancestralidade de cada commit e os vínculos dos 24 componentes e nove projetos com a matriz. Os itens de comparação permanecem vinculados aos ensaios de cada entrega. [Roteiro e evidências por entrega](roteiro-vereda.md)

A execução com Go 1.27.4 em Windows instalou a pseudoversão local `v0.0.0-20261204021447-de88188f740d`. O módulo consumidor passou em três testes de integração e em `go vet`. A CLI instalada gerou um segundo módulo, que passou em `go test` e executou `hello`. `go test -count=1` e `go vet` passaram no framework, CMS e livraria. A regressão de TLS do CMS passou depois de dar ao teste tempo suficiente para observar a rejeição do certificado sob carga. O timeout do servidor de demonstração continua em um segundo.
