# Vereda

Primeira fatia de um framework web em Go inspirado nas convenções do CakePHP. O CMS de exemplo responde a `GET /articles` com uma página de artigos e seus autores e a `GET /articles/{slug}` com um artigo e seu autor. As duas leituras respondem HTML com layout para o navegador e JSON para clientes de API. `POST /articles` cria um artigo com validação e regras no estilo do Cake. A relação obrigatória `articles.user_id → users.id` é declarada em `ArticlesTable`. A action escolhe quando carregá-la.

## Princípio

> Ser fiel ao CakePHP na experiência de desenvolvimento, nas convenções e nos recursos, mas ser idiomático em Go na implementação e na arquitetura interna.

Quem vem do CakePHP deve reconhecer os nomes, as convenções de pastas e tabelas, os comandos do console e do Bake e os recursos da instalação padrão. Por dentro, o Vereda usa o que Go oferece de melhor: interfaces pequenas, structs tipadas, erros explícitos, `context.Context`, `net/http` e a biblioteca padrão, sem traduzir PHP linha a linha.

**Vereda** é o nome do framework. O módulo Go usa `github.com/gabrielsouto/vereda` e o código original é distribuído sob a [licença MIT](LICENSE).

O [CMS](#rodar-a-primeira-rota) acompanha o tutorial do CakePHP. A [livraria](examples/livraria/README.md) oferece os cadastros das nove tabelas e compara suas relações com CakePHP 5.4.5. O [benchmark](benchmark/README.md) registra as medições de listagem, consulta e gravação.

O [inventário de paridade](docs/paridade-cakephp.md) acompanha os componentes do CakePHP e os casos verificados no Vereda. O [roteiro de 38 entregas](docs/roteiro-vereda.md) fixa a ordem, o escopo, as dependências e os testes de aceite de cada item restante.

Para importar o ORM de outro projeto Go, rode `go get github.com/gabrielsouto/vereda/orm@latest`. Os módulos dos exemplos usam `replace` para apontar para o framework do mesmo clone. [Notas da v0.2.0](release-notes/v0.2.0.md)

`python scripts/validar-modulo.py` valida o commit atual em um consumidor Go externo, instala a CLI e testa uma aplicação gerada pelo Bake. [Verificação de compatibilidade](docs/paridade-cakephp.md#compatibilidade-em-módulo-go-independente)

## Rodar a primeira rota

Com Go 1.26 ou superior, execute na raiz do projeto. O CMS é um segundo módulo que importa o framework pelo `replace` no seu `go.mod`.

```sh
go -C examples/cms test -v -count=1 ./...
go -C examples/cms run .
```

Em outro terminal, abra <http://127.0.0.1:8080/articles> no navegador para ver a página HTML. Para receber JSON, peça-o no cabeçalho `Accept`: no PowerShell, `curl.exe -i -H "Accept: application/json" http://127.0.0.1:8080/articles`; no WSL, `curl -i -H 'Accept: application/json' http://127.0.0.1:8080/articles`. Para gerar o executável no Windows, rode `go -C examples/cms build -o cms.exe .` e depois `.\examples\cms\cms.exe`. O esquema e os dados da demonstração estão embutidos no executável.

```json
{
  "articles": [
    {"id":10,"title":"Primeira pauta","user_id":7,"user":{"id":7,"email":"lia@example.org"}},
    {"id":20,"title":"Mapa da feira","user_id":9,"user":{"id":9,"email":"rui@example.org"}},
    {"id":30,"title":"Notas de campo","user_id":7,"user":{"id":7,"email":"lia@example.org"}}
  ],
  "paging": {"count":3,"totalCount":3,"perPage":20,"pageCount":1,"currentPage":1,"requestedPage":1,
             "start":1,"end":3,"hasPrevPage":false,"hasNextPage":false}
}
```

O modo padrão cria um SQLite em memória a cada inicialização. Os testes HTTP passam pelo roteador, pela action e pelo driver SQLite. Eles conferem títulos, IDs, autores, ordem, paginação, status, tipo JSON e número de consultas. Um dos testes esvazia apenas `articles`, mantém os usuários e exige uma lista vazia. A opção `-v` mostra as consultas que chegaram a `database/sql` em cada caso.

## A mesma action em CakePHP e Go

A referência é o tutorial oficial de CMS do CakePHP 5.x. O tutorial usa paginação e HTML no índice. Aqui o índice responde JSON, com a página de artigos ordenada por ID, o autor de cada um e os dados da paginação. A versão de comparação é **CakePHP 5.4.5**. [Tutorial do controller](https://book.cakephp.org/5.x/tutorials-and-examples/cms/articles-controller.html) · [Versão de referência](https://github.com/cakephp/cakephp/releases/tag/5.4.5)

No CMS CakePHP, a declaração em `ArticlesTable::initialize()` é `$this->belongsTo('Users')->setForeignKey('user_id')->setJoinType('INNER');`. A chave estrangeira é obrigatória no esquema. O nome da propriedade hidratada segue a convenção singular `user`. [Associações do CakePHP](https://book.cakephp.org/5.x/orm/associations.html)

```php
protected array $paginate = ['limit' => 20, 'maxLimit' => 100];

public function index(): void
{
    $this->viewBuilder()->setClassName(JsonView::class);
    $query = $this->Articles->find()
        ->contain(['Users'])
        ->select(['Articles.id', 'Articles.title', 'Articles.user_id', 'Users.id', 'Users.email'])
        ->orderBy(['Articles.id' => 'ASC']);

    try {
        $articles = $this->paginate($query);
    } catch (NotFoundException) {
        // ...404 com {"error":"Recurso não encontrado"}
    }

    $this->set('articles', $articles);
    $this->set('paging', array_intersect_key($articles->pagingParams(), array_flip(self::PAGING)));
    $this->viewBuilder()->setOption('serialize', ['articles', 'paging']);
}
```

No CMS Go, o autor da aplicação escreve a action a seguir. O registro da rota `web.JSONQuery(articles.Index)` entrega a query string à action e liga o retorno tipado ao JSON.

```go
var articlesPaging = orm.PageSettings{Limit: 20, MaxLimit: 100}

func (c ArticlesController) Index(ctx context.Context, query url.Values) (ArticleList, error) {
    page, err := c.Articles.Find().Contain(c.Articles.Users).OrderByID().
        Paginate(ctx, articlesPaging.Request(query))
    if errors.Is(err, orm.ErrPageOutOfBounds) {
        return ArticleList{}, web.ErrNotFound
    }
    return ArticleList{Articles: page.Items, Paging: page.Paging}, err
}
```

`Find`, `Contain` e `OrderByID` preparam a consulta. `Paginate(ctx, ...)` a executa com o contexto da requisição e devolve a página ou o erro do banco. O equivalente à hidratação do Cake fica em `NewArticles`: a aplicação indica as colunas e os campos das structs que receberão cada valor. Isso exige mais código de mapeamento no Go e deixa visível quais campos entram na resposta.

```sql
SELECT articles.id, articles.title, articles.user_id, users.id, users.email
FROM articles
INNER JOIN users ON articles.user_id = users.id
ORDER BY articles.id ASC
OFFSET @offset ROWS FETCH NEXT @limit ROWS ONLY  -- no SQLite: LIMIT @limit OFFSET @offset

SELECT COUNT(*) FROM articles INNER JOIN users ON articles.user_id = users.id
```

O banco devolve uma linha por artigo com os campos do autor. O framework percorre esse resultado uma vez. Por exemplo, os artigos 10 e 30 compartilham a autora 7 e chegam na mesma consulta. Essa implementação aceita uma associação obrigatória por consulta e usa a convenção de chave de destino `id`.

### Paginação

`?page=2&limit=10` funciona como no Cake. Os detalhes abaixo foram conferidos contra o `NumericPaginator` do CakePHP 5.4.5:

- **Configuração.** `orm.PageSettings` faz o papel de `$paginate`, com `limit` 20 e `maxLimit` 100.
- **Conversão dos valores.** `PageSettings.Request` converte `page` e `limit` como o `(int)` do PHP: `"2abc"` vale 2, `"abc"` vale 0 e `" 1"` vale 1. Depois aplica página mínima 1 e limite entre 1 e `maxLimit`.
- **Página além da última.** O Cake lança `NotFoundException`. Em Go, `Paginate` devolve `orm.ErrPageOutOfBounds` e a action responde `404`. Nos dois, isso acontece depois das duas consultas.
- **Ordem das consultas.** A página vem primeiro e o `COUNT(*)` depois, com o mesmo `JOIN`. Sem o `JOIN`, um `INNER JOIN` que descartasse artigos daria um total errado.
- **Dados da paginação.** O objeto `paging` traz os nomes de `pagingParams()` do Cake: `count`, `totalCount`, `perPage`, `pageCount`, `currentPage`, `requestedPage`, `start`, `end`, `hasPrevPage` e `hasNextPage`.
- **Ordem obrigatória.** `Paginate` recusa uma consulta sem `OrderByID`. O SQL Server exige `ORDER BY` para `OFFSET`, e sem ordem definida as páginas poderiam repetir artigos.

**Dialeto.** A paginação é o primeiro SQL que muda entre bancos. `orm.Dialect` guarda essa diferença, como o driver configurado em `Datasources` no Cake. O `main.go` escolhe `orm.SQLServer` quando há `CMS_SQLSERVER_DSN` e `orm.SQLite` no modo de demonstração.

**Diferenças observadas no SQL Server.**
- **Parâmetros.** O Cake escreve `OFFSET` e `FETCH` com números literais, o que gera um plano em cache por combinação de página e limite. O Go envia `@offset` e `@limit` como parâmetros e reaproveita um único plano.
- **Página gigante.** Numa página como `99999999999999999999`, o Cake satura o deslocamento em `OFFSET 9223372036854775807` e consulta o banco. O Go percebe que o deslocamento não cabe em `int`, pula a consulta da página e responde `404` só com o `COUNT(*)`.
- **Notação científica.** `page=1e3` vale 1000 no PHP 8 e 1 no Go.

**A forma do índice mudou.** Até o passo 4, `GET /articles` devolvia uma lista. Agora devolve `{"articles": [...], "paging": {...}}`, nas duas aplicações. O [benchmark](benchmark/README.md) foi refeito com a nova resposta.

## Buscar um artigo pelo slug

O tutorial de CMS do Cake abre um artigo com `findBySlug($slug)->firstOrFail()`. Na referência PHP, a action `view` devolve o mesmo JSON do índice e troca a exceção por um `404` com corpo JSON, para que as duas respostas possam ser comparadas campo a campo. A rota é `$builder->get('/articles/{slug}', 'Articles::view')->setPass(['slug'])`. [Tutorial do controller](https://book.cakephp.org/5.x/tutorials-and-examples/cms/articles-controller.html)

```php
public function view(string $slug): void
{
    $article = $this->Articles->findBySlug($slug)
        ->contain(['Users'])
        ->select(self::FIELDS)
        ->first();

    if ($article === null) {
        $this->setResponse($this->getResponse()->withStatus(404));
        $this->set('article', ['error' => 'Recurso não encontrado']);
    } else {
        $this->set('article', $article);
    }
    $this->viewBuilder()->setClassName(JsonView::class)->setOption('serialize', 'article');
}
```

Em Go, o finder mágico do Cake vira um método explícito na Table da aplicação. Ele reaproveita a mesma consulta do índice e pede ao framework uma única linha com `OneBy`:

```go
func (t ArticlesTable) FindBySlug(ctx context.Context, slug string) (entity.Article, error) {
    return t.Find().Contain(t.Users).OneBy(ctx, "slug", slug)
}
```

A action traduz a ausência do registro, que o ORM sinaliza com `sql.ErrNoRows`, em `web.ErrNotFound`. Esse é o papel do `firstOrFail()` no Cake. Qualquer outro erro, como o banco fora do ar, vira `500` com `{"error":"Erro interno"}` e é registrado no log.

```go
func (c ArticlesController) View(ctx context.Context, slug string) (entity.Article, error) {
    article, err := c.Articles.FindBySlug(ctx, slug)
    if errors.Is(err, sql.ErrNoRows) {
        return article, web.ErrNotFound
    }
    return article, err
}
```

A rota usa o padrão do `http.ServeMux` da biblioteca padrão: `mux.HandleFunc("GET /articles/{slug}", web.JSONParam("slug", articles.View))`. O valor do slug segue como parâmetro SQL (`@lookup`), nunca concatenado ao texto da consulta. O nome da coluna é validado contra um padrão de identificador antes de entrar no SQL.

```sql
SELECT articles.id, articles.title, articles.user_id, users.id, users.email
FROM articles
INNER JOIN users ON articles.user_id = users.id
WHERE articles.slug = @lookup
```

A coluna `slug` é única. Nos bancos SQL Server criados antes desta rota, o [script de migração](examples/cms/data/sqlserver/001_article_slug.sql) acrescenta a coluna, preenche os três artigos fictícios e cria `ux_articles_slug`. O script de preparação o executa sempre, e ele não faz nada quando a coluna já existe.

## Criar um artigo

`POST /articles` recebe `{"title": "...", "user_id": 7}`, grava o artigo e responde `201` com o mesmo JSON de `GET /articles/{slug}` e o cabeçalho `Location: /articles/{slug}`. Dados inválidos recebem `422` com os erros no formato de `$entity->getErrors()` do Cake:

```json
{"errors": {"title": {"_empty": "Informe o título"}, "user_id": {"_existsIn": "Autor inexistente"}}}
```

No Cake, a action segue o `add()` do tutorial. A diferença é responder JSON em vez de redirecionar com Flash.

```php
public function add(): void
{
    $article = $this->Articles->newEntity($this->request->getData());
    $this->viewBuilder()->setClassName(JsonView::class);

    if (!$this->Articles->save($article)) {
        $this->setResponse($this->getResponse()->withStatus(422));
        $this->set('errors', $article->getErrors());
        $this->viewBuilder()->setOption('serialize', ['errors']);

        return;
    }
    // ...relê o artigo com o autor e responde 201 com Location
}
```

Em Go, a action tem os mesmos dois passos. `NewEntity` faz o papel de `newEntity()` com `validationDefault()`, e `Save` faz o papel de `save()` com `buildRules()`. O registro `web.Created(articles.Add, controller.Location)` decodifica o corpo, escreve o `201` e o `Location` e transforma `validation.Errors` em `422`.

```go
func (c ArticlesController) Add(ctx context.Context, in entity.ArticleInput) (entity.Article, error) {
    article, err := c.Articles.NewEntity(in)
    if err != nil {
        return article, err
    }
    if err := c.Articles.Save(ctx, &article); err != nil {
        return article, err
    }
    saved, err := c.Articles.FindBySlug(ctx, article.Slug)
    saved.Slug = article.Slug
    return saved, err
}
```

Onde cada parte do Cake foi parar:

| CakePHP 5.4.5 | Vereda | O que acontece |
| --- | --- | --- |
| `$_accessible` na [Entity `Article`](reference/cakephp/src/Model/Entity/Article.php) | struct [`ArticleInput`](examples/cms/model/entity/article.go) | Só `title` e `user_id` entram. `id` e `slug` enviados no corpo são ignorados. |
| `validationDefault()` | `ArticlesTable.NewEntity` | `requirePresence` → `_required`, `notEmptyString` → `_empty`, `scalar`, `integer`, `minLength(10)` e `maxLength(200)`. Cada campo para no primeiro erro (`setStopOnFailure()` no Cake). Nenhuma consulta ao banco. |
| `buildRules()` com `existsIn` e `isUnique` | `ArticlesTable.Save` com `RelatedExists` e `ExistsBy` | Uma consulta para o autor e outra para o slug. As duas rodam sempre, e os erros se somam. |
| `beforeRules` com `Text::slug()` | `slug()` com `text.Slug` | O slug é `strtolower(Text::slug($title))`, limitado a 191 caracteres. |
| `save()` → `INSERT ... OUTPUT INSERTED.*` | `Insert` → `INSERT ... VALUES (@title, @slug, @user_id)` | O banco gera o `id`. |

**O slug é gerado em `beforeRules`, não em `beforeSave` como no tutorial.** O Cake confere as regras antes de disparar `Model.beforeSave`. Um slug criado em `beforeSave` não seria visto pelo `isUnique()`, e o título repetido só falharia no índice único, com erro `500`.

**`validation.Field` responde às perguntas que o validador do Cake faz ao array da requisição.** Ele informa se o campo veio no corpo (`requirePresence`), se veio `null` (`notEmptyString`) e se o tipo é compatível (`scalar`, `integer`). Em Go, o JSON é decodificado direto em tipos. Sem esse invólucro, um campo ausente e um campo vazio teriam o mesmo valor zero.

**`text.Slug` reproduz `Text::slug()`.** O Cake usa o transliterador do ICU. Em Go, a decomposição Unicode do pacote `golang.org/x/text` remove os acentos, e uma tabela pequena cobre `ß`, `æ`, `ø`, `©` e similares. Os [testes do slug](text/slug_test.go) comparam 26 títulos com a saída real do Cake. O único caso divergente conhecido são outros alfabetos. O Cake translitera `日本語のタイトル` para `ri-ben-yunotaitoru`, e o Go descarta esses caracteres, exceto os acima de U+7FFF.

**Consultas por requisição.** A validação não consulta o banco. Um `POST` bem-sucedido faz quatro operações nas duas versões: duas consultas de regra, um `INSERT` e a releitura com o autor. O Cake executa as regras e o `INSERT` numa transação. O Go ainda não usa transação. Nos dois casos, dois pedidos simultâneos com o mesmo título podem passar pelo `isUnique`. Nesse caso, o índice único barra o segundo `INSERT`, que termina em `500`.

**Diferenças conhecidas no `422`.**
- **`user_id` como texto numérico.** Com `"9"`, o Cake aceita pela regra `integer`. O Go responde `integer`, porque decodifica direto para `int64`.
- **Título numérico.** Com `1234567890`, o Cake aceita por `scalar`. O Go responde `scalar`.
- **JSON malformado.** O Go responde `400` com `{"error":"JSON inválido"}`. O Cake lança `BadRequestException` no `BodyParserMiddleware`, e essa resposta não foi comparada.

**CSRF.** O formulário exige o par de cookie e campo oculto nas duas versões. Na API Go, envie `Content-Type: application/json` no `POST /articles`. Essa rota usa proteção de origem e mantém o fluxo de autenticação da API. [Sessão, políticas e formulários](docs/paridade-cakephp.md#sessão-políticas-e-formulários)

**Chave gerada pelo banco.** O `id INTEGER PRIMARY KEY` do esquema já é gerado pelo SQLite. No SQL Server, a [migração 002](examples/cms/data/sqlserver/002_article_identity.sql) recria `articles` com `IDENTITY`, preservando os ids 10, 20 e 30. Logo depois da migração, o próximo artigo recebe o id 31. Artigos apagados não devolvem seus ids, então cada rodada do comparador avança a numeração.

## Telas HTML com layout

`GET /articles` e `GET /articles/{slug}` respondem HTML para o navegador e JSON para quem pede `Accept: application/json`. É o mesmo mecanismo do Cake 5: o controller declara `viewClasses()` com `JsonView`, e o Cake escolhe a view pelo `Accept`. Sem o cabeçalho, ou com `*/*`, a resposta é HTML. `POST /articles` é a API JSON. A criação pelo navegador usa a tela `/articles/add`, descrita em [Formulário de criação](#formulário-de-criação).

Os templates seguem as convenções de pasta do Cake:

| CakePHP 5.4.5 | Vereda |
| --- | --- |
| `templates/layout/default.php` com `$this->fetch('title')` e `$this->fetch('content')` | `templates/layout/default.html` com `{{template "title" .}}` e `{{template "content" .}}` |
| `templates/Articles/index.php` com `$this->assign('title', 'Artigos')` | `templates/Articles/index.html` com `{{define "title"}}Artigos{{end}}` |
| `<?= h($article->title) ?>` | `{{.Title}}`: o `html/template` escapa sozinho, conforme o contexto (texto, atributo, URL) |
| `$this->Html->link($article->title, ['action' => 'view', $article->slug])` | `<a href="/articles/{{.Slug}}">{{.Title}}</a>` |
| `$this->Paginator->prev()`, `numbers()`, `next()` e `counter()` | `{{with paginator .Paging}}{{.Prev "« Anterior"}}{{.Numbers}}{{.Next "Próxima »"}}{{.Counter "..."}}{{end}}` |
| `throw new NotFoundException()` com `templates/Error/...` | `web.ErrNotFound` com `templates/Error/not_found.html` |

No Go, a rota indica o template e a forma de ler a requisição:

```go
mux.HandleFunc("GET /articles", web.Render(views, "Articles/index", web.Query(articles.Index)))
mux.HandleFunc("GET /articles/{slug}", web.Render(views, "Articles/view", web.Param("slug", articles.View)))
```

A action não mudou: ela devolve os dados tipados. O `web.Render` decide entre JSON e o template com o layout. Os templates ficam embutidos no executável com `//go:embed`. Um template com erro de sintaxe interrompe a inicialização, em vez de falhar na primeira visita.

**O `Paginator` reproduz a marcação do `PaginatorHelper`.** Ele gera os mesmos `<li class="prev disabled">`, `<li class="active"><a href="">2</a></li>` e `rel="next"`. Segue também as regras de URL do `generateUrl()`: a página 1 sai sem `page`, e o `limit` entra no link só quando difere do padrão. A janela de números usa o mesmo cálculo do `modulus` 8. Para isso, `orm.Paging` ganhou o campo `Limit`, fora do JSON, como o `limit` de `pagingParams()`.

**O slug agora entra na consulta.** Os links precisam dele. No Cake, a Entity o esconde do JSON com `$_hidden = ['slug']`. No Go, isso já era feito por `json:"-"`. O JSON não mudou, mas o `SELECT` das duas versões passou a ler `articles.slug`.

**A comparação com o Cake é por conteúdo.** O comparador reduz o HTML a tags, atributos e texto, com entidades decodificadas e sem a indentação. Assim, o `&#39;` do Go e o `&#039;` do PHP contam como iguais, e a quebra de linha entre dois `<li>` não conta como diferença. Com `--html`, ele faz 13 pedidos às duas aplicações, entre eles:
- índice, páginas com `limit=1` e página além da última;
- artigos existentes e um artigo inexistente;
- os `Accept` de navegador, `*/*`, ausente e `application/json`, além de dois casos em que HTML e JSON disputam a preferência.

Com `--escrita`, o comparador também cria um artigo com o título `<b>Negrito</b> & "aspas" 'simples'` e confere que as duas aplicações o mostram como texto, sem a tag `<b>`.

**Diferenças conhecidas.**
- **Números com milhar.** O `counter()` do Cake formata números com o separador de milhar da localidade (`1,000` em `en_US`). O Go escreve `1000`.
- **Valores de q.** O Cake agrupa as preferências do `Accept` pelo texto do `q`, e `q=1` e `q=1.0` viram grupos separados. O Go reproduz isso, mas desempata pela ordem de aparição.

## Formulário de criação

`/articles/add` é a tela do `add()` do tutorial: o `GET` mostra o formulário e o `POST` salva. Os casos seguem o Cake:
- **Dados válidos.** Grava `Artigo salvo.` no Flash e redireciona com `302` para a lista, que mostra a mensagem uma única vez.
- **Erros de validação ou de regra.** Mostra o formulário de novo com os valores digitados, a mensagem de cada campo, a classe `form-error` e o Flash `Não foi possível salvar o artigo.`.

A API `POST /articles` continua igual e chama a mesma action `Add`.

```go
mux.Handle("GET /articles/add", addForm(views, articles))
mux.Handle("POST /articles/add", addForm(views, articles))

web.Form[entity.ArticleInput, entity.Article, controller.AddForm]{
    View: views, Template: "Articles/add",
    Load: articles.LoadAddForm, // autores do <select>, como find('list')
    Save: articles.Add,         // a mesma action da API JSON
    Redirect: "/articles", Saved: "Artigo salvo.", Failed: "Não foi possível salvar o artigo.",
}
```

No Cake, o `add()` faz tudo isso numa action só e separa a API pelo `Content-Type`: um corpo JSON recebe `201`/`422`, e um formulário recebe Flash e redirect. No Go, a tela e a API são duas rotas que compartilham a action. O template usa o helper `form`, que gera a marcação do `FormHelper`, e o layout mostra o Flash com `{{flash}}`, como `$this->Flash->render()`:

```html
{{with form .}}
<form method="post" accept-charset="utf-8" action="/articles/add">
    {{.Text "title" "Título" 200}}
    {{.Error "slug"}}
    {{.Select "user_id" "Autor" "Escolha o autor" $.Data.Users}}
    <button type="submit">Salvar artigo</button>
</form>
{{end}}
```

O erro de slug repetido não tem campo próprio na tela, porque o slug é calculado do título. Nas duas versões, ele aparece com `$this->Form->error('slug')` / `{{.Error "slug"}}`, logo abaixo do título.

**Formulário e JSON entram pelo mesmo `ArticleInput`.** Os valores de um formulário chegam como texto. `validation.Field.SetFormValue` aplica as regras do Cake: a string vazia conta como campo vazio (`_empty`), e `"7"` é um inteiro válido. Um campo que não veio no formulário continua `_required`.

**Proteção contra CSRF: mesma garantia, mecanismo diferente.**
- **No Cake**, o `CsrfProtectionMiddleware` grava um token num cookie e o `FormHelper` o repete num campo oculto `_csrfToken`. Um `POST` sem o par recebe `403`.
- **No Go**, `web.CSRF` confere o token do formulário contra o cookie assinado. `http.CrossOriginProtection` também usa os cabeçalhos `Sec-Fetch-Site` e `Origin` para recusar pedidos de outro site. Origem cruzada, token ausente e token incorreto recebem `403`.
- **Pedidos sem esses cabeçalhos passam.** São clientes que não são navegadores, como curl, scripts e a API JSON. Um navegador antigo, sem `Sec-Fetch-Site`, também é protegido, pelo `Origin`.
- **No Application.php** da referência, o Cake continua dispensando o token para corpos JSON, como no passo 4.

**Flash.** O Cake guarda o Flash na sessão do PHP. No CMS em Go, a mensagem viaja num cookie `HttpOnly` que a próxima página HTML lê e apaga. O template escapa os textos antes de exibi-los.

**A comparação, com `--formulario`.**
- **Leitura semântica.** O comparador lê de cada formulário o que o usuário vê e envia: campos, valores, opções selecionadas, mensagens de erro, classes de erro, Flash e botão. A marcação que cada framework acrescenta fica de fora, como `data-validity-message` e `oninvalid` do `FormHelper` e o campo oculto `_csrfToken`.
- **Casos de erro.** O formulário vazio e seis envios inválidos deram o mesmo resultado nas duas versões: campos vazios, campos ausentes, título curto com aspas, slug repetido, autor não numérico e autor inexistente.
- **Outro site.** Um `POST` com `Sec-Fetch-Site: cross-site` recebeu `403` nas duas.
- **Envio válido.** Respondeu `302`, a lista seguinte mostrou o Flash uma vez, e as duas listas tiveram o mesmo HTML.

## Editar e excluir

Com `edit` e `delete`, o CMS tem o CRUD completo do tutorial. A lista mostra, em cada linha, o link "Editar" e o botão "Excluir", que pede confirmação.

| CakePHP 5.4.5 | Vereda |
| --- | --- |
| `edit($slug)`: `findBySlug()->firstOrFail()`, `patchEntity()` e `save()` | `Edit(ctx, slug, in)`: `FindBySlug`, `PatchEntity` e `SaveChanges` |
| `patchEntity()` mantém os campos que não vieram, porque `requirePresence('title', 'create')` só vale na criação | `PatchEntity` mantém os campos ausentes. A validação é a mesma de `NewEntity`, sem a obrigatoriedade |
| `save()` grava só os campos alterados (*dirty*) | `SaveChanges(ctx, antes, depois)` compara as duas versões e passa a `UpdateByID` só as colunas que mudaram |
| `isUnique(['slug'])` só confere campos alterados; o slug não muda na edição | `checkRules` confere o slug só na criação |
| `delete($slug)` com `allowMethod(['post', 'delete'])` | rota `POST /articles/delete/{slug}`; um `GET` recebe `405` do `ServeMux` |
| `$this->Flash->success('O artigo ... foi excluído.')` e `redirect()` | `web.Post` executa a action, grava o Flash com a mensagem devolvida e redireciona |

O `web.Form` ganhou o campo `Param`. A mesma estrutura atende a criação (`/articles/add`) e a edição (`/articles/edit/{slug}`). Na edição, o `Load` devolve os valores atuais do artigo, e um slug inexistente vira `404`.

**Como no tutorial, o slug não muda quando o título é editado.** Isso mantém os links antigos válidos. A contrapartida é que o slug pode deixar de corresponder ao título.

**A comparação, com `--crud`.**
- **Formulário.** A tela de edição e o erro de um título curto saíram iguais nas duas versões.
- **Edição cruzada.** O Go edita um artigo e as duas aplicações leem o mesmo JSON. Depois o Cake desfaz a edição e as duas leem de novo.
- **Exclusão cruzada.** Cada aplicação exclui um artigo criado pela API da outra e mostra o Flash. O artigo passa a dar `404` nas duas.
- **Recusas.** As duas respondem `405` a um `GET` na exclusão, `404` a um slug inexistente (na edição e na exclusão) e `403` a uma exclusão vinda de outro site.

## Tags: a segunda tabela, com belongsToMany

Os artigos ganharam tags, como no capítulo de tags e usuários do tutorial. São duas tabelas: `tags` (`id`, `title` único) e a junção `articles_tags`, com `ON DELETE CASCADE` dos dois lados. Nos dados fictícios, "Primeira pauta" tem `cakephp` e `go`, "Mapa da feira" tem `feira` e "Notas de campo" não tem tags.

| CakePHP 5.4.5 | Vereda |
| --- | --- |
| `$this->belongsToMany('Tags', ['sort' => ['Tags.title' => 'ASC']])` | `orm.BelongsToMany[entity.Article, entity.Tag]{Through: "articles_tags", ForeignKey: "article_id", TargetForeignKey: "tag_id", Sort: "title", ...}` |
| `contain(['Users', 'Tags'])`: `JOIN` para Users e uma segunda consulta com `IN` para Tags | `Contain(t.Users, t.Tags)`: o mesmo par de consultas. `BelongsTo` entra como `JOIN` e `BelongsToMany` como consulta extra |
| campo virtual `tag_string`, com `_getTagString()` e `$_accessible` | `TagString` em `ArticleInput` e `Article.TagList()` |
| `beforeSave` com `_buildTags()`, e o `save()` grava a junção na estratégia `replace` | `saveTags` e `BelongsToMany.Link`, que apaga as ligações que saíram e insere as novas |
| `save()` atômico | `orm.Transaction`: o artigo, as tags novas e as ligações entram numa transação |
| `find('tagged', tags: $tags)` e a rota `/articles/tagged/*` | `FindTagged` com `Matching("title", ...)` ou `NotMatching()`, e a rota `GET /articles/tagged/{tags...}` |

No JSON, `GET /articles/{slug}` e a criação pela API trazem `"tags": [...]`. A lista paginada não carrega tags, como no Cake sem `contain('Tags')`. No Go, o campo usa `json:"tags,omitzero"`: fica fora quando as tags não foram carregadas e sai como `[]` quando foram carregadas sem itens. No Cake, a `Entity` `Tag` esconde o `_joinData` com `$_hidden`.

**Duas correções em relação ao tutorial, nas duas versões.**
- **`tag_string` vazio remove as tags.** No tutorial, `if ($entity->tag_string)` ignora a string vazia, e não havia como tirar todas as tags de um artigo. Aqui vale a presença do campo: o Cake confere `isDirty('tag_string')` e o Go, `TagString != nil`. Quando o campo não vem, as tags ficam como estão.
- **"Go" reaproveita a tag "go".** O tutorial compara títulos com diferença de maiúsculas. No SQL Server, com colação que não diferencia maiúsculas, isso tentaria criar "Go" ao lado de "go" e o índice único daria `500`. As duas versões buscam com `LOWER(title)` e comparam sem diferenciar maiúsculas.

**Migrações por banco.** As tags entraram como `data/sqlite/003_tags.sql`, que o `demoDB` aplica em ordem de nome depois do esquema, e `data/sqlserver/003_tags.sql`, que cria as tabelas com `IDENTITY`. As duas gravam as mesmas tags fictícias. O script de preparação também concede a `vereda_app` as permissões de leitura e escrita nas tabelas novas.

**O Cake precisou de `ArticlesTagsTable`.** O esqueleto desliga as classes de Table genéricas (`allowFallbackClass(false)`), e a tabela de junção precisa de uma classe própria, mesmo vazia.

**A comparação, com `--tags`.**
- **Listas por tag.** Cinco listas deram o mesmo JSON e o mesmo HTML nas duas versões: uma tag, duas tags, uma tag inexistente, a lista sem tags e uma tag isolada. O artigo com tags e o formulário de edição preenchido também saíram iguais.
- **Criação pela API.** O Go criou um artigo com `"Go, novas ideias, go, , feira"`, e as duas aplicações leram as tags `feira`, `go` e `novas ideias`.
- **Edição pelo formulário.** O Cake trocou essas tags duas vezes, por `"Novas ideias, cakephp"` e depois por `""`. O Go leu o mesmo resultado nas duas vezes.

## Gerador estilo Bake

O gerador escreve rótulos, ações, paginação, mensagens Flash e erros de validação em português. Os nomes de domínio vêm da tabela e das colunas descritas no esquema.

O `bake all` do Vereda lê o esquema de uma tabela e gera o CRUD completo, como o `bin/cake bake all` do Cake:

```powershell
go -C examples/cms run ./cmd/bake all tags            # esquema do SQLite da demonstração
go -C examples/cms run ./cmd/bake all tags --update   # regrava só os arquivos que ninguém editou
go -C examples/cms run ./cmd/bake all tags --force    # sobrescreve arquivos existentes
go -C examples/cms run ./cmd/bake model tags          # só a entidade e a Table
go -C examples/cms run ./cmd/bake fixture tags --count 3
go -C examples/cms run ./cmd/bake model               # lista as tabelas
go -C examples/cms run ./cmd/bake all --everything    # todas as tabelas com id
```

Como no Cake, `bake model`, `bake controller`, `bake template` e `bake fixture` geram cada parte em separado, e `all` no lugar do nome da tabela gera todas. Num projeto criado pelo `bake project`, os mesmos comandos rodam pela própria aplicação (`go run . bake all tags`), com os drivers e as `datasources` dela.

Sem opção, arquivos existentes ficam como estão, como a resposta padrão `n` do Bake. O gerador guarda em `.bake/manifest.json` o hash do que gravou; `--update` compara com esse hash e só regrava o que continua igual ao gerado. Para criar uma aplicação nova ou um comando de console, veja [Bake de aplicações e comandos](docs/paridade-cakephp.md#bake-de-aplicações-e-comandos).

Com `CMS_SQLSERVER_DSN` ou `CMS_MYSQL_DSN` definido, o esquema vem do SQL Server ou do MySQL. Os três bancos geraram arquivos idênticos para `tags`.

| Arquivo gerado | Papel | No Cake |
| --- | --- | --- |
| `model/entity/tag.go` | `Tag` e `TagInput` (os campos aceitos, como `$_accessible`) | `src/Model/Entity/Tag.php` |
| `model/table/tags.go` | `TagsTable` com a projeção, `belongsToMany` e a validação tirada do esquema | `src/Model/Table/TagsTable.php` |
| `controller/tags.go` | `Index` paginado, `View`, `Add`, `Edit` e `Delete` | `src/Controller/TagsController.php` |
| `routes_tags.go` | `/tags`, `/tags/view/{id}`, `/tags/add`, `/tags/edit/{id}` e `/tags/delete/{id}` | as rotas de `fallbacks()` |
| `templates/Tags/{index,view,add,edit}.html` | Telas com `Paginator->sort()`, `first`/`last`, `postLink` e select múltiplo | `templates/Tags/*.php` |
| `fixture/tags.go` | `TagsRecords` e a `testsuite.Fixture` que os insere | `tests/Fixture/TagsFixture.php` |
| `tags_baked_test.go` | Percorre o CRUD no SQLite | `tests/TestCase/...` |

**O gerador mora no framework e o comando, na aplicação.**
- **No framework**, o pacote [`bake`](bake) lê o esquema por `database/sql` com consultas específicas para SQLite, SQL Server e MySQL. Os arquivos são gerados com `text/template`.
- **Na aplicação**, o comando [`cmd/bake`](examples/cms/cmd/bake/main.go) abre a conexão com os drivers dela. É a mesma divisão entre o plugin Bake e o `bin/cake` do app.
- **As rotas** entram num arquivo próprio, que se registra em `bakedRoutes`. Assim o `routes.go` não precisa ser editado a cada tabela.

**O que é lido do esquema e o que vira código, como o Bake faz.**

- **`BelongsTo`.** Uma FK inteira simples para `id` gera `BelongsTo` ou `OptionalBelongsTo` conforme a coluna aceite `NULL`. O detalhe mostra o nome ou título do relacionado. O formulário usa um seletor e a gravação valida a referência, como `existsIn` no Cake.
- **Relações inversas.** Para uma FK inteira simples que aponta para `id`, a FK com unicidade própria gera `HasOne` e as demais geram `HasMany`. O `Get` gerado passa essas associações a `Contain` e a página de detalhe exibe os registros relacionados com links para o cadastro de destino. Gere também as tabelas de destino para usar suas entidades e rotas. [Exemplo na livraria](examples/livraria/README.md#gerar-os-cadastros-com-o-bake)
- **Validação.** Uma coluna `NOT NULL` vira `requirePresence` e `notEmptyString`. Um `NVARCHAR(191)` vira `maxLength(191)`, e um índice único vira `validateUnique`. As mensagens são as padrão do Cake, em inglês, como "This field cannot be left empty".
- **Erros por campo.** Como o validador gerado pelo Bake não para no primeiro erro, um campo pode ter várias mensagens. O helper de formulário as mostra numa lista, como o `FormHelper`.
- **Associações.** Uma chave estrangeira vira `belongsTo`. Uma tabela de junção que segue a convenção de nomes (`articles_tags`) vira `belongsToMany`, com o select múltiplo `articles._ids` no formulário e a lista de "Related Articles" na visualização.
- **Campo de exibição.** O display field é `title`, `name` ou `label`, como no Cake.

**O Bake real rodou no Cake de referência.**
- `bin/cake bake all Tags` gerou o `TagsController`, a `TagsTable`, a `Entity` `Tag` e os templates, que foram copiados para `reference/cakephp`.
- Depois do bake, ajustei uma única coisa à mão nas duas versões: o `$_hidden = ['_joinData']` da `Entity` `Tag`, para o JSON dos artigos não mudar.
- O Bake foi instalado com o `composer install` das dependências de desenvolvimento do esqueleto.

**A comparação, com `--bake`.** As duas versões geradas foram comparadas pelo navegador:
- **Índice.** Mostrou as mesmas linhas. O `index` do Bake pagina sem `ORDER BY` e a ordem fica a cargo do banco, enquanto o do Vereda ordena por id. Por isso as linhas são comparadas sem ordem.
- **Formulário e erros.** O formulário vazio e quatro envios inválidos deram os mesmos campos, mensagens e Flash: título vazio, título repetido, título com 192 caracteres e envio sem campos.
- **CRUD cruzado.** Uma tag criada com dois artigos em uma aplicação foi vista, editada (outro título e outro artigo) e excluída pela outra, com os Flash "Registro salvo." e "Registro excluído.".
- **Id inexistente.** `/tags/view/999999` e `/tags/edit/999999` responderam `404` nas duas.

O Bake usa a chave primária nos links que gera. O CMS usa o slug para os artigos, então as duas versões personalizam o template da ficha da tag para gerar os links pelas rotas com nome. O comparador verifica os destinos de visualização, edição e exclusão e segue o link de visualização. [Rotas com nome](docs/paridade-cakephp.md#primeiro-caso-entregue--rotas-com-nome)

## MySQL como segundo banco

O CMS também roda em **MySQL 8.4**, num segundo contêiner do mesmo `compose.yaml`. A comparação completa com o CakePHP passou nos dois bancos com os mesmos casos.

```powershell
.\scripts\mysql-local.ps1                    # sobe o MySQL e configura CMS_MYSQL_DSN e CMS_MYSQL_URL
$env:CMS_HTTP_ADDR = '127.0.0.1:8082'
go -C examples/cms run .
```

O CakePHP lê `CMS_MYSQL_URL` no `app_local.php` e usa o driver `Mysql`; sem ela, continua no SQL Server. Para a referência, inicie o PHP com `-d extension=pdo_mysql` (porta 8766 no laboratório) e compare:

```powershell
python scripts/comparar-artigos.py --go 8082 --cake 8766 --banco mysql --detalhe --html
```

**O que mudou no framework.**
- **Parâmetros.** O driver `go-sql-driver/mysql` não aceita parâmetros nomeados. O ORM continua escrevendo `@title` com `sql.Named`, e `orm.Positional(db)` troca cada `@nome` por `?` e ordena os valores. É a mesma ideia do Cake, que prepara a consulta para cada driver. O `main.go` só aplica o adaptador quando a conexão é MySQL. As transações continuam passando por ele.
- **Dialeto.** `orm.MySQL` usa `LIMIT`/`OFFSET`, como o SQLite.
- **Bake.** O `bake all` também lê o esquema do MySQL (`information_schema`). Os arquivos gerados para `tags` saíram idênticos aos gerados a partir do SQLite e do SQL Server.

**Esquema e migrações.**
- **Arquivos compartilhados.** O `schema.sql` e o `seed.sql` são os mesmos. O MySQL aceita `NVARCHAR` e o `INTEGER PRIMARY KEY` deles.
- **Chave estrangeira na coluna.** O MySQL ignora o `REFERENCES` escrito na própria coluna. A migração `data/mysql/002_article_auto_increment.sql` cria a chave estrangeira e põe `AUTO_INCREMENT` em `articles.id`. A `003_tags.sql` cria as tags.
- **Migração aplicada uma vez.** No MySQL, o `ALTER TABLE ... ADD CONSTRAINT` não pode rodar duas vezes. Por isso o `mysql-local.ps1` registra cada migração aplicada na tabela `vereda_migrations`, e a próxima execução a pula.
- **Colação.** O banco usa `utf8mb4_0900_ai_ci`, que não diferencia maiúsculas nem acentos. Os índices únicos tratam "go" e "Go" como iguais, como no SQL Server. O SQLite diferencia.

**Ajustes no laboratório.**
- **Duas senhas no compose.** O `compose.yaml` exige as senhas dos dois serviços. Por isso cada script de preparação carrega as duas, mesmo subindo um só.
- **Uma conexão por sessão.** O script do SQL Server apaga `CMS_MYSQL_DSN` e `CMS_MYSQL_URL` da sessão, e o do MySQL apaga `CMS_SQLSERVER_DSN`.
- **Cache de esquema do Cake.** O Cake guarda o esquema pelo nome da conexão, e os dois servidores de referência usam a mesma cópia do esqueleto. O `app_local.php` dá ao cache um prefixo por banco (`mysql_cake_model_`, `sqlserver_cake_model_`).

## Login e autorização

Os capítulos de autenticação e autorização do tutorial também foram feitos. Ler continua aberto. Criar, editar e excluir exigem login, e só o autor edita ou exclui o próprio artigo.

**Para entrar no laboratório,** use `lia@example.org` (autora de "Primeira pauta" e "Notas de campo") ou `rui@example.org` (autor de "Mapa da feira"). Os dois têm a senha de laboratório `vereda-lab`, gravada como hash bcrypt pelas migrações `004_users_password.sql` dos três bancos.

| CakePHP 5.4.5 (plugins Authentication 3.3 e Authorization 3.5) | Vereda |
| --- | --- |
| `AuthenticationMiddleware` com os autenticadores Session e Form | `web.Auth.Middleware`, que lê a sessão e põe o usuário no contexto |
| `allowUnauthenticated(['index', 'view', 'tags'])`; as demais actions exigem login | `protect(...)` nas rotas de escrita, com `web.Auth.Require` |
| `unauthenticatedRedirect` com `queryParam => 'redirect'` | `/users/login?redirect=/articles/add`. Como no Cake, só um `GET` leva o `redirect` |
| `UsersController::login()` com `getResult()` e `getLoginRedirect()` | `UsersController.Login`, com `web.SafeRedirect`, que só aceita caminhos locais |
| `DefaultPasswordHasher` (`password_hash` do PHP) | `auth.CheckPassword` (bcrypt), que lê os hashes `$2y$` gravados pelo PHP |
| `$article->user_id = $this->request->getAttribute('identity')->getIdentifier()` | `web.Identity[entity.User](ctx)` em `Add` |
| `ArticlePolicy::canEdit()` e `canDelete()` com `$this->Authorization->authorize($article)` | `ArticlesController.owned`, que devolve `web.ErrForbidden` (403) |
| `$this->Identity->get('email')` no layout | `{{identity}}` no layout |

**O cookie guarda só o identificador da sessão.** O Cake guarda a identidade na sessão do PHP. O CMS em Go configura `web.Auth` com um `MemorySessionStore`, com validade absoluta de 8 horas. O logout revoga o identificador no servidor. Reiniciar o processo Go encerra as sessões armazenadas em memória. `SESSION_KEY` continua assinando os cookies auxiliares de formulário. Na ausência da variável, o servidor sorteia uma chave a cada início. Um banco fora do ar responde `500`.

**O autor saiu do formulário e da API.** `user_id` deixou o `$_accessible` (no Go, o `ArticleInput`), e o autor é sempre o usuário logado. Um `user_id` no corpo é ignorado, inclusive na edição. O bake também protege a criação, a edição e a exclusão das tabelas que gera. No Cake, o `TagsController` gerado ganhou `allowUnauthenticated(['index', 'view'])`.

**Duas decisões que divergem do comportamento padrão do Cake.**
- **Senha depois de um login inválido.** O `FormHelper` devolve a senha digitada ao formulário. Na referência, `'value' => ''` a deixa vazia, como no Go.
- **Conferência de autorização opcional.** O `AuthorizationMiddleware` usa `requireAuthorizationCheck => false`. Assim, só `edit` e `delete` de artigos consultam a política, e as outras actions não precisam chamar `skipAuthorization()`.

**A comparação, com `--auth`, e as outras seções com login.**
- **Rotas protegidas.** As telas de criação e edição de artigos e a criação de tags redirecionam para o login com o `?redirect=` certo nas duas versões. A API, sem sessão, vai para `/users/login` sem `redirect`.
- **Login.** O login inválido deu o mesmo formulário e o mesmo Flash. O válido voltou para `/articles/add`, o layout mostrou "Logado como lia@example.org", e o logout encerrou a sessão.
- **Autoria.** Logada como lia, uma das aplicações recebeu `403` ao abrir a edição, editar e excluir "Mapa da feira", que é de rui. A outra também.
- **Seções anteriores.** As seções de escrita entram como lia, e a edição de "Mapa da feira" entra como rui. A comparação completa passou no SQL Server e no MySQL.

## Onde editar

| Parte | Responsabilidade |
| --- | --- |
| [Framework ORM](orm/table.go), [paginação](orm/paginate.go) e [belongsToMany](orm/belongs_to_many.go) | Construir o SELECT, carregar cada linha na entidade tipada, paginar, inserir linhas e consultar existência para as regras. |
| [Framework HTTP](web/json.go) | Passar o contexto e a query string da requisição à action, decodificar o corpo JSON e escrever a resposta com o status certo. |
| [Framework de validação](validation/validation.go) | Guardar erros no formato do Cake e registrar presença, `null` e tipo de cada campo de entrada. |
| [Framework de texto](text/slug.go) | Gerar slugs como `Text::slug()`. |
| [Senhas](auth/password.go) e [sessão e login](web/auth.go) | Conferir senhas bcrypt, assinar a sessão, exigir login e responder 403. |
| [Gerador](bake) e [comando bake](examples/cms/cmd/bake/main.go) | Ler o esquema e gerar o CRUD de uma tabela. |
| [Console](console) e [comandos do CMS](examples/cms/cmd/cms/main.go) | Registrar comandos e subcomandos, validar argumentos e opções, publicar ajuda e completion, perguntar e encadear. [Exemplo](docs/paridade-cakephp.md#console-e-comandos-do-catálogo) |
| [Esquemas](schema/schema.go), [runner de migrations](migrate/runner.go) e [versões do CMS](examples/cms/migrations) | Declarar tabelas, índices e chaves por dialeto, aplicar e reverter versões e ler o esquema do banco. [Exemplo](docs/paridade-cakephp.md#construção-de-esquemas-e-evolução-de-migrations) |
| [Cache](cache/cache.go), [backends](cache/store.go) e [configuração do CMS](examples/cms/data/cache.go) | Guardar resultados com prazo e grupos, ler consultas pelo cache e invalidar depois do commit. [Exemplo](docs/paridade-cakephp.md#cache-do-catálogo-entre-processos) |
| [Logging](logging/logging.go), [requisições](logging/http.go) e [SQL](orm/log.go) | Mandar registros a destinos por nível e canal, seguir o request_id da requisição, do erro e da consulta e mascarar credenciais. [Exemplo](docs/paridade-cakephp.md#logs-correlacionados-por-requisição) |
| [Mailer](mailer/mailer.go), [mensagens](mailer/message.go), [transportes](mailer/transport.go) e [resumo do CMS](examples/cms/mail/digest.go) | Compor e-mail com templates, texto, HTML e anexos e entregar por SMTP, em memória nos testes ou no servidor de laboratório. [Exemplo](docs/paridade-cakephp.md#e-mail-com-templates-anexos-e-smtp-de-laboratório) |
| [Comandos de manutenção](command/command.go), [tabela de rotas](web/route_table.go), [cache de esquema](schema/cache.go) e [extração de mensagens](i18n/extract.go) | Listar e conferir rotas, limpar caches e grupos, montar o cache de esquema e gerar `.pot` pelo console. [Exemplo](docs/paridade-cakephp.md#comandos-de-manutenção-rotas-cache-esquema-e-traduções) |
| [Fila de jobs](queue/queue.go), [backend SQL](queue/sql.go) e [comandos do CMS](examples/cms/cmd/cms/queue.go) | Enfileirar com atraso e limite de tentativas, executar com workers concorrentes, tentar de novo e tratar falhas. [Exemplo](docs/paridade-cakephp.md#fila-de-jobs-com-tentativas-e-workers-concorrentes) |
| [Elasticsearch](search/elasticsearch.go) e [console de pesquisa](examples/cms/cmd/cms/search.go) | Mapear documentos, pesquisar com filtros e paginação e trocar um índice após reindexação. [Exemplo](docs/paridade-cakephp.md#pesquisa-e-reindexação-no-elasticsearch) |
| [Locks](lock/lock.go), [backends](lock/engines.go) e [comandos do CMS](examples/cms/cmd/cms/lock.go) | Adquirir um recurso por nome com prazo, esperar com limite e liberar só com o token do titular. [Exemplo](docs/paridade-cakephp.md#locks-nomeados-entre-processos) |
| [Rotas do CMS](examples/cms/routes.go) e [controller](examples/cms/controller/articles.go) | Ligar o caminho à action e escolher a leitura. |
| [Table do CMS](examples/cms/model/table/articles.go) e [entidades](examples/cms/model/entity/article.go) | Declarar a associação, mapear cada coluna e escrever validação, regras e slug. Regras de consulta próprias dos artigos também pertencem à Table. |
| [Esquema](examples/cms/data/schema.sql) e [dados](examples/cms/data/seed.sql) | Reproduzir as duas tabelas, os índices e a massa fictícia. |
| [Migrações do SQL Server](examples/cms/data/sqlserver) e [do SQLite](examples/cms/data/sqlite) | Atualizar os bancos do laboratório: slug, chave gerada pelo banco e tags. |
| [Framework de views](view/view.go) e [Paginator](view/paginator.go) | Combinar layout e templates e gerar os links de página como o `PaginatorHelper`. |
| [Negociação de conteúdo](web/negotiation.go) | Escolher HTML ou JSON pelo cabeçalho `Accept`. |
| [Formulário](web/form.go), [Flash](web/flash.go) e [helper de formulário](view/form.go) | Atender GET/POST de uma tela de formulário, guardar a mensagem para a próxima página e gerar os campos como o `FormHelper`. |
| [Templates do CMS](examples/cms/templates) | Layout, telas de artigos e páginas de erro. |
| [Teste HTTP](examples/cms/routes_test.go), [teste HTML](examples/cms/html_test.go) e [teste do formulário](examples/cms/form_test.go) | Exercitar o ponto de entrada do CMS em JSON, em HTML e pelo formulário. |
| [Controller em PHP](reference/cakephp/src/Controller/ArticlesController.php), [Table em PHP](reference/cakephp/src/Model/Table/ArticlesTable.php), [Entity em PHP](reference/cakephp/src/Model/Entity/Article.php), [rotas em PHP](reference/cakephp/config/routes.php), [Application em PHP](reference/cakephp/src/Application.php) e [templates em PHP](reference/cakephp/templates) | Trechos completos para a aplicação de referência do CakePHP. |

## SQL Server local

O laboratório usa SQL Server 2025 Enterprise Developer em Docker Desktop com contêineres Linux. Em 1º de dezembro de 2026, a imagem oficial `mcr.microsoft.com/mssql/server:2025-latest` executou o **CU11, build 17.0.5065.9**, com nível de compatibilidade 170. O digest testado foi `sha256:05644dad1266ca3d445d1e8f6d2ebb9a6a03df9a39376e0f7b48917356dca9d9`. A tag pode mudar. [Imagem e documentação da Microsoft](https://learn.microsoft.com/en-us/sql/linux/quickstart-install-connect-docker?view=sql-server-ver17)

No PowerShell 7 ou no Windows PowerShell 5.1, execute na raiz do projeto:

```powershell
docker desktop start
.\scripts\sqlserver-local.ps1
$env:CMS_HTTP_ADDR = '127.0.0.1:8081'
go -C examples/cms run .
```

O [script de preparação](scripts/sqlserver-local.ps1) cria o contêiner, as tabelas, os índices e os dados fictícios na primeira execução e aplica as migrações em `examples/cms/data/sqlserver`. O volume Docker preserva o banco entre reinicializações. O SQL Server atende em `127.0.0.1:11433`. As aplicações conectam como `vereda_app`, que lê as duas tabelas e insere em `articles`. O login `vereda_reader`, só de leitura, usado até o passo 3, continua no servidor e não é mais usado. As senhas são geradas no computador e protegidas com a conta Windows em `%LOCALAPPDATA%\Vereda`. O script configura `CMS_SQLSERVER_DSN` e `SECURITY_SALT` no processo atual. O salt do Cake também fica guardado em `%LOCALAPPDATA%\Vereda` e é o mesmo a cada início. O Cake assina o cookie `csrfToken` com ele, e um salt novo invalidaria o cookie que o navegador já tem, com o erro "Missing or invalid CSRF cookie" ao enviar o formulário. Em outro terminal, rode o script novamente para obter a conexão. Para parar apenas o banco, use `docker stop vereda-sqlserver-1`.

O script funciona nas duas versões do PowerShell. Os comandos enviados ao contêiner não levam aspas duplas internas, porque o Windows PowerShell 5.1 as descarta ao chamar o `docker`. O lote SQL passa por um `sed` que remove o BOM UTF-8 que alguns consoles acrescentam ao pipe, porque o `sqlcmd` o leria como parte do SQL.

## Reproduzir a comparação com CakePHP

Use PHP com `pdo_sqlsrv`, `intl` e `mbstring` e o driver Microsoft ODBC 18. A verificação local usou PHP 8.2.23, PDO_SQLSRV 5.12.0 e CakePHP 5.4.5. Para preparar uma cópia nova do esqueleto fora do repositório, execute a partir da raiz, com Composer no PATH:

```powershell
$cake = Join-Path $env:LOCALAPPDATA 'Vereda/cake-cms'
composer create-project cakephp/app $cake '5.4.0' --no-install --no-scripts
composer --working-dir="$cake" config platform.php 8.2.23
composer --working-dir="$cake" require cakephp/cakephp:5.4.5 cakephp/authentication:3.3.7 cakephp/authorization:3.5.3 --update-no-dev --no-scripts
Copy-Item reference/cakephp/src/* "$cake/src" -Recurse -Force
Copy-Item reference/cakephp/config/*.php "$cake/config" -Force
Copy-Item reference/cakephp/templates/* "$cake/templates" -Recurse -Force
New-Item -ItemType Directory -Path "$cake/plugins" -Force | Out-Null
Copy-Item reference/cakephp/plugins/* "$cake/plugins" -Recurse -Force
Copy-Item reference/cakephp/webroot/* "$cake/webroot" -Recurse -Force
```

A cópia instalada neste computador já contém esses arquivos. Depois de alterar o esquema, apague `tmp/cache/models` na cópia do Cake para ele reler as colunas. Para iniciar a referência em outro terminal PowerShell na raiz:

```powershell
.\scripts\sqlserver-local.ps1
$cake = Join-Path $env:LOCALAPPDATA 'Vereda/cake-cms'
Set-Location $cake
php -S 127.0.0.1:8765 -t webroot webroot/index.php
```

Neste computador a extensão PDO_SQLSRV foi carregada só no processo do PHP 8.2.23. Para usar exatamente esse runtime, substitua a última linha por:

```powershell
$dll = "$env:LOCALAPPDATA/Vereda/php-drivers512/Windows/php_pdo_sqlsrv_82_ts_x64.dll"
& D:/php/php8223/php.exe -n -d extension_dir=D:/php/php8223/ext -d extension=intl -d extension=mbstring -d extension=openssl -d "extension=$dll" -S 127.0.0.1:8765 -t webroot webroot/index.php
```

Com as duas aplicações em execução, rode na raiz:

```powershell
python scripts/comparar-artigos.py --detalhe --html
```

O comparador confere HTTP 200, tipo JSON e a lista esperada, incluindo ordem, IDs numéricos, títulos, e-mails e paginação nas duas respostas. Em seguida, pede dez combinações de `page` e `limit`, inclusive valores inválidos e páginas além da última, e exige o mesmo status e o mesmo JSON nas duas aplicações. Com `--detalhe`, ele também abre `/articles/{slug}` para os três artigos e exige `404` com `{"error":"Recurso não encontrado"}` para um slug inexistente. Para o cenário vazio, prepare cada servidor com `.\scripts\sqlserver-local.ps1 -ListaVazia` antes de iniciá-lo e use `python scripts/comparar-artigos.py --vazia --detalhe`. Essa opção usa `vereda_cms_empty`, um segundo banco com o mesmo esquema. O comparador aceita `--go` e `--cake` para testar portas alternativas.

Para repetir uma comparação inteira sem montar os terminais à mão, `.\scripts\validar-cms.ps1` cria uma base fictícia em cada banco, sincroniza `reference/cakephp` na cópia do Cake, inicia os dois servidores em portas livres e repassa os sinalizadores: `.\scripts\validar-cms.ps1 -Comparar '--formatos','--html'`. `-Console` compara também os comandos de linha, `-Comparar '--cache'` divide o cache em arquivos entre servidor e console, `-Comparar '--logs'` confere o request_id nos arquivos de log, `-Manutencao` compara routes, cache, schema_cache e i18n extract, `-Fila` executa jobs com workers Go e CakePHP na mesma tabela, `-Mailer` entrega o resumo do catálogo a um SMTP de laboratório, `-Locks` disputa locks entre processos de console, `-Migracoes` aplica e reverte as migrations nas duas ferramentas em bases vazias novas, e `-Bancos mysql` limita a um banco.

Para conferir o painel **Meus artigos**, entre no CMS e abra `/admin`. O comparador `--rotas --base-teste $base` verifica o prefixo, os links por nome e as rotas protegidas usando a base fictícia da próxima seção. [Escopos e prefixos no CMS](docs/paridade-cakephp.md#escopos-e-prefixos-no-cms)

### Comparação com escrita

Crie uma base descartável com o esquema e os dados fictícios. Use um nome novo por rodada se um teste anterior foi interrompido.

O sinalizador `--timestamp` confere `created`, `modified`, o contador de artigos por autor e o rollback. Os scripts de preparação aplicam as migrações 005 e 006 para adicionar esses campos aos bancos existentes. [Timestamp nos artigos](docs/paridade-cakephp.md#timestamp-nos-artigos)

```powershell
$base = 'vereda_teste_' + [guid]::NewGuid().ToString('N').Substring(0, 12)
.\scripts\sqlserver-local.ps1 -BancoTeste $base
$base
$env:CMS_HTTP_ADDR = '127.0.0.1:18083'
go -C examples/cms run .
```

Em outro terminal, atribua o nome mostrado acima a `$base`, rode `.\scripts\sqlserver-local.ps1 -BancoTeste $base` e inicie o CakePHP com os comandos desta seção, na porta `18767`. Com as duas aplicações rodando, use o mesmo nome no terminal do comparador.

```powershell
python scripts/comparar-artigos.py --go 18083 --cake 18767 --base-teste $base --detalhe --html --escrita --formulario --crud --tags --bake --auth
```

Para testar no MySQL, prepare os dois servidores com `.\scripts\mysql-local.ps1 -BancoTeste $base`, carregue `pdo_mysql` no PHP e passe `--banco mysql` ao comparador. Antes dos pedidos que enviam dados, o comparador insere uma tag com nome único na base indicada, exige que os dois servidores a mostrem e a remove. Durante as verificações, a limpeza de artigos e tags também usa só essa base. As bases de teste ficam disponíveis no contêiner para inspeção.

Com `--escrita`, o comparador envia seis corpos inválidos às duas aplicações e exige o mesmo `422` com os mesmos erros. Depois, cada aplicação cria um artigo. A outra lê esse artigo pelo slug e recusa o mesmo título com `_isUnique`. Ao final, o comparador remove os artigos que criou.

**Resultado observado.** Em SQL Server, as duas actions passaram com os três artigos e também com `[]`. Na listagem com dados, uma requisição Go acrescentou uma execução do SELECT com JOIN ao contador do SQL Server. No CakePHP, o log registrou consultas de metadados no primeiro acesso e um único SELECT com JOIN na requisição seguinte. Os testes HTTP existentes em SQLite também passaram.

**Busca por slug, em 1º de dezembro de 2026.** Com os três artigos e com o banco vazio, as duas aplicações devolveram o mesmo artigo e o mesmo `404`. O SQL Server registrou as duas leituras como uma consulta parametrizada com `JOIN` por pedido. O Cake envia o parâmetro como `nvarchar(4000)`. O driver Go envia `nvarchar` com o tamanho de cada slug, o que gera um plano em cache por tamanho. O conteúdo JSON é igual, mas o Cake escreve o `ã` de `não` como a sequência de escape `\u00e3` e o Go grava o caractere em UTF-8. Os testes em SQLite cobrem também um slug com apóstrofo e a falha de banco com `500`.

**Criação, em 1º de dezembro de 2026.** Os sete corpos inválidos receberam o mesmo `422` e os mesmos erros nas duas aplicações. O Go criou o artigo 31 e o Cake o 32, cada um com `201`, `Location` e autor. Cada aplicação leu o artigo criado pela outra com o mesmo JSON e recusou o título repetido. Uma segunda rodada criou os artigos 33 e 34 com o mesmo resultado. No SQL Server, cada criação somou duas consultas de regra, um `INSERT` e a releitura nas duas versões. Os testes em SQLite cobrem também o JSON malformado, com `400`, e o banco indisponível, com `500`.

O [benchmark de GET /articles](benchmark/README.md) registra p95, requisições por segundo, memória, operações SQL e comandos de reprodução.
