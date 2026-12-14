# Paridade com uma instalação padrão do CakePHP

Este roteiro cobre o que um desenvolvedor pode usar a partir de uma instalação limpa do CakePHP, incluindo as ferramentas que o Composer instala por padrão em desenvolvimento. O equivalente no Vereda pode ser uma API Go, um comando ou um recurso da biblioteca padrão. O critério é que a aplicação consiga realizar a mesma tarefa, com resultados equivalentes nos casos normais, nos erros e nas opções documentadas.

O princípio que orienta cada item: **ser fiel ao CakePHP na experiência de desenvolvimento, nas convenções e nos recursos, mas ser idiomático em Go na implementação e na arquitetura interna.**

## Referência reproduzida

```powershell
composer create-project --no-interaction --prefer-dist cakephp/app cake-padrao 5.4.0
Set-Location cake-padrao
composer show --locked
php bin/cake.php --help
```

A instalação observada com PHP 8.5.10 e Composer 2.10.3 resolveu `cakephp/cakephp` 5.4.5, `migrations` 5.2.6, `bake` 3.8.1, `debug_kit` 5.2.4, `chronos` 3.5.2, `twig-view` 2.1.3, `plugin-installer` 2.0.3, `cakephp-codesniffer` 5.3.2, `mobiledetectlib` 4.11.0, `dotenv` 4.0.0 e `phpunit` 13.4.8. O Composer instalou 89 pacotes, incluindo transitivos. O comando de ajuda exibiu `twig-view compile` mesmo com Twig chegando de forma transitiva. O SHA-256 do lock observado foi `7AE32C281F4589AC4BD22EE29E1CE0DE8B95B173B43383083E34E46B7E2704FC`. Uma nova resolução pode atualizar os transitivos dentro das restrições do esqueleto. [Esqueleto 5.4.0](https://github.com/cakephp/app/tree/5.4.0) · [Núcleo 5.4.5](https://github.com/cakephp/cakephp/tree/5.4.5)

`composer check` passou na referência recém-instalada, com 9 testes, 23 asserções e a checagem de estilo dos 11 arquivos selecionados pelo esqueleto.

O escopo inclui a superfície de aplicação desses pacotes, inclusive capacidades que precisam de um serviço ou extensão para serem ativadas. As bibliotecas transitivas entram pelo comportamento que oferecem à aplicação e às ferramentas instaladas. Authentication, Authorization, Queue, Elasticsearch e REPL exigem instalação à parte nessa referência. O CMS e a livraria servem como ambientes de prova. O framework, a CLI e o esqueleto de aplicação são o produto avaliado. [Manifesto Composer](https://github.com/cakephp/app/blob/5.4.0/composer.json) · [Plugins habilitados pelo esqueleto](https://github.com/cakephp/app/blob/5.4.0/config/plugins.php)

## Lista de implementação e verificação

**Implementar** identifica um delta confirmado no código ou no inventário do Vereda. **Conferir** requer comparação detalhada e implementação de cada diferença revelada. **Em andamento** indica que já há código ou evidência para parte do critério. **Verificado** indica que as capacidades da linha têm aceite registrado. O [inventário anterior](paridade-cakephp.md) indica onde reaproveitar os testes, e o [roteiro anterior](roteiro-vereda.md) registra as entregas já aceitas.

### Aplicação nova, console e plugins

| ID | Estado | Trabalho e critério de aceite |
| --- | --- | --- |
| IP-01 | Verificado | A aplicação instalada por versão, sem `replace`, passou nos testes de entrada web e CLI, startup, home, estáticos, páginas, erros 400/500, layouts padrão/Ajax/e-mail, Flash e schemas de sessão e tradução. [Aceite da instalação](#ip-01-e-ip-02--aplicação-gerada). |
| IP-02 | Verificado | O bootstrap aplica a configuração padrão/local/ambiente, `.env`, configuração de logs, cache, e-mail, bancos, sessão, locale e debug. Os testes cobrem configuração ausente ou inválida e isolamento entre desenvolvimento e produção. [Bootstrap e modo debug](#ip-01-e-ip-02--aplicação-gerada) · [Configuração de logs](#ip-02--configuração-de-logs) · [Cache da aplicação](#ip-02--cache-da-aplicação) · [E-mail](#ip-02--e-mail) · [Conexões](#ip-02--conexões-de-banco). |
| IP-03 | Verificado | O console fornece `server`, `version`, `benchmark` em desenvolvimento e `counter_cache`. Os aceites cobrem ajuda, argumentos, autocompletar, saída, falhas e encerramento dos servidores Go, PHP e FrankenPHP. [Aceites executados](#ip-03--console-da-instalação). |
| IP-04 | Verificado | Comandos `routes` (list/check/generate), `cache` (list/clear/clear_all/clear_group), `schema_cache` (build/clear) e `i18n` (extract/init) aceitos nos comparadores e testes de manutenção, com seleção de configuração, erros, sobrescrita, extração do núcleo e diagnóstico de marcadores. [Aceites](#ip-04--comandos-de-manutenção). |
| IP-05 | Verificado | Registro compilado, dependências, hooks configuráveis, bootstrap, middleware, rotas e comandos por ambiente. `plugin list/loaded/load/unload` comparados com CakePHP, inclusive opcionais ausentes e configuração persistente. `go get` e registro explícito substituem Composer e descoberta dinâmica; `list --details` expõe metadados da versão ligada. [Aceites](#ip-05--hooks-e-ativação-de-plugins). |
| IP-06 | Verificado | Publicação de todos ou de um plugin, copy/remove/symlink, overwrite gerenciado, link relativo, fallback de assets embarcados e remoção seletiva. Comparação direta com os comandos CakePHP e testes de proteção de caminhos. Destino deliberadamente `webroot/plugins/<nome>` e recusa de diretórios não gerenciados. [Aceite executado](#ip-06--opções-de-publicação). |

### HTTP, controllers e apresentação

| ID | Estado | Trabalho e critério de aceite |
| --- | --- | --- |
| IP-07 | Em andamento | Fechar variantes de rotas `DashedRoute`, `EntityRoute`, `InflectedRoute`, `PluginShortRoute`, `RedirectRoute` e rotas genéricas. Comparar parâmetros opcionais, defaults, destino, host, método, extensões, prefixos, fallback, precedência e ida e volta entre casar e gerar URL. |
| IP-08 | Em andamento | Fechar controllers e componentes. Testar seleção de actions por convenção, composição, ordem e interrupção de callbacks, redirect, renderização e fallback, Pages, Flash, paginação e revalidação. Cobrir também extensões via plugins e respostas de erro. |
| IP-09 | Em andamento | Fechar o contrato HTTP de entrada e saída. Cobrir cookies e atributos, redirecionamento, URL/base/host/proxy, negociação de tipo/idioma, cabeçalhos, streaming, download/ranges, detecção de método e dispositivo móvel/tablet, limites e formas de upload. Comparar casos inválidos e conteúdo vazio. |
| IP-10 | Em andamento | Fechar a pilha padrão do esqueleto (`ErrorHandler`, validação de host, `Asset`, `Routing`, `BodyParser`, `CsrfProtection`). Conferir também os middlewares disponíveis no núcleo, incluindo cookie criptografado, CSRF com sessão, segurança de cabeçalhos, CSP, HTTPS e rate limit. Verificar ordem, configuração por rota e respostas esperadas com dados fictícios. |
| IP-11 | Verificado | Sessões configuráveis em memória, arquivo, cache, banco e motor da aplicação, com regeneração, expiração, destruição e cookies. A comparação com CakePHP 5.4.5 cobre proteção de múltiplos formulários na mesma ação, campos desbloqueados, inputs gerados, mensagens e sessão em múltiplas requisições. [Motores de sessão](#ip-02-e-ip-11--motores-de-sessão) · [Proteção de formulários](#ip-11--proteção-de-formulários). |
| IP-12 | Verificado | Comparação HTTP real CakePHP/Go, métodos, query, JSON, formulário, multipart, Basic Auth, cookies, redirects, gzip, HEAD e erros; TLS, proxy autenticado, timeout, cancelamento e streams testados com net/http local. [Aceite](#ip-12--contrato-http-contra-servidor-local). |
| IP-13 | Em andamento | Fechar o sistema de views. Comparar resolução de arquivos por app/plugin/tema, prioridade e cache de layouts e elements, blocks, cells, helpers personalizados, serialização JSON/XML, Ajax, respostas de erro e views de e-mail. |
| IP-14 | Em andamento | Fechar funções dos helpers `Breadcrumbs`, `Flash`, `Form`, `Html`, `Number`, `Paginator`, `Text`, `Time` e `Url`. Cobrir controles e widgets, selects agrupados, inputs associados, atributos, templates, contexto de erro, ativos, links POST, navegação, escape e localização. Comparar DOM e comportamento dos formulários. |
| IP-15 | Verificado | `templates compile` (`all`, `file`, `plugin`) equivale a `twig-view compile`; o pacote `view` oferece os filtros e funções do Twig e do TwigView com os mesmos nomes, blocos padrão como `fetch()`, layouts, elements, temas, templates de plugin e helpers da aplicação como extensões. Templates são compilados uma vez na inicialização (o cache do Twig). [Aceite executado](#ip-15--equivalente-ao-twig-view). |
| IP-16 | Verificado | Erros HTTP por status/tipo, renderização HTML/JSON/XML, renderer alternativo, fallback, logs e recuperação de panic na action, console e bootstrap. Comparação de status e testes de instalação versionada em debug/produção. Detalhes privados de 5xx ficam no logger mesmo em debug. [Aceites](#ip-16--renderização-alternativa-e-recuperação-de-erros). |

### Banco, migrations, ORM e modelos

| ID | Estado | Trabalho e critério de aceite |
| --- | --- | --- |
| IP-17 | Verificado | Driver pgx, binds, identidade, tipos (booleano, decimal, bigint, UUID, binário, data, timestamp com precisão/fuso, JSON/JSONB e NULL), DDL/migrations, inspeção, quoting de SELECT/Table e associações, paginação, action HTTP, CRUD gerado por CLI e migrations específicas. Comparação PostgreSQL com CakePHP e regressão dos quatro bancos aprovadas. Os contratos gerais de tipos, constraints, behaviors e consultas continuam nos IP-18 a IP-25. [Aceite](#ip-17--aceite-da-integração-postgresql). |
| IP-18 | Em andamento | Conexões nomeadas, transações, savepoints e tipos PostgreSQL exercitados. JSON nativo MySQL, UUID e datetimeoffset SQL Server, identidade/nulabilidade SQLite e precisão temporal no DDL, catálogo e diff dos três bancos com tipo nativo. Restam aliases, tipos customizados, conversão de lotes, enum, variantes de catálogo/pool. [Precisão temporal](#ip-18-e-ip-25--precisão-temporal-do-schema). |
| IP-19 | Em andamento | SELECT e Table tipados, binds, expressões, joins, subconsultas, UNION/INTERSECT/EXCEPT e variantes ALL por dialeto, CTEs, janelas, tuplas, paginação, quoting de identificadores e CRUD/lotes. Comparações PostgreSQL e regressões SQLite/MySQL/SQL Server aprovadas. Restam variantes de escrita, funções/expressões, hints e bloqueios por dialeto. [Conjuntos](#ip-19--interseção-e-diferença-de-conjuntos). |
| IP-20 | Em andamento | Table com finders, chaves simples/compostas, CRUD/lotes, seleção de colunas e quoting, regras de aplicação e callbacks já exercitados. Completar descoberta e aliases, tabelas genéricas, valores virtuais/ocultos, marshalling de campos permitidos e aninhados e variantes de eventos. |
| IP-21 | Em andamento | Quatro tipos de associação, leitura em lote, filtros, optional belongsTo, chaves/aliases, matching, nested contain e estratégias select/subquery, inclusive com quoting em PostgreSQL e SQLite. Restam junction data, associações compostas, variantes de joins e matching, paginação e demais comparações de N+1. |
| IP-22 | Em andamento | CRUD, chaves compostas, saveMany/deleteMany, link/append/unlink transacionais, rollback e quoting de escrita já exercitados. Restam variantes de regras, cascatas, estratégias de associação, concorrência e comparação integral de persistência de grafos. |
| IP-23 | Em andamento | Fechar `Timestamp`, `CounterCache`, `Tree` e `Translate`, incluindo estratégias de tradução, configuração, finders, hooks, escopos, reconstrução, atualização em lote e limites transacionais. Aproveitar os testes atuais do CMS e acrescentar as variantes que faltam. |
| IP-24 | Em andamento | Completar validação e Forms, incluindo catálogo de regras por tipo e locale, mensagens e contexto, conjuntos e condições em create/update, dados ausentes/zero/nulos, callbacks, formulários sem tabela, arrays aninhados e regras relacionais de unicidade e referência. |
| IP-25 | Em andamento | Rename, alteração de tipo/nulabilidade, snapshot/diff, recriação SQLite conservadora, identidade e chaves manuais SQLite, tipos nativos e precisão temporal com alteração/reversão nos bancos compatíveis. Gerador CLI aceita tipos por dialeto. Restam variantes de constraints, defaults e operações de alteração. [Aceites](#ip-17-e-ip-25--postgresql-e-evolução-de-esquema). |
| IP-26 | Verificado | O projeto gerado tem `migrations migrate`, `rollback`, `status` (texto e JSON), `mark_migrated`, `dump` e `reset`, com `--connection`, `--plugin`, alvo, quantidade, `--dry-run` e `--fake`. O histórico de cada plugin fica separado, como `{plugin}_phinxlog`. `upgrade` não se aplica: o Vereda nunca teve o armazenamento legado do Phinx que ele converte. [Aceite executado](#ip-26-e-ip-27--migrations-e-seeds-no-projeto-gerado). |
| IP-27 | Verificado | `seeds run/status/reset` com seleção por nome (com ou sem o sufixo Seed), dependências ordenadas e executadas antes, recusa de ciclos, idempotentes, `--force`, `--fake`, `--dry-run`, confirmação interativa, transação por seed e registro em `vereda_seeds` por plugin e conexão. [Aceite executado](#ip-26-e-ip-27--migrations-e-seeds-no-projeto-gerado). |

### Cache, logs, correio, localização e APIs auxiliares

| ID | Estado | Trabalho e critério de aceite |
| --- | --- | --- |
| IP-28 | Verificado | Backends `Redis` (go-redis, `SET NX`, `INCRBY`, `SCAN` por prefixo), `Memcached` (gomemcache, `add`, `incr/decr`, limpeza por `lru_crawler metadump`), motor `apcu` como memória única do processo, `memory`, `file` e `null` com `Add`, `Increment`, `Decrement`, `ReadMany`, `WriteMany`, `DeleteMany`, grupos e expiração; contadores em texto decimal; `fallback` do perfil como no Cake. [Aceite executado](#ip-28--engines-de-cache). |
| IP-29 | Verificado | Backends `lock.File` (lock do sistema operacional via gofrs/flock, token e prazo em `.json` ao lado), `lock.Redis` (`SET NX PX`, liberação e renovação por script Lua que confere o token), `lock.Memcached` (`add`, liberação e renovação por CAS) e `lock.Null`, além de `Memory` e `SQL`. Mesmo roteiro do CakePHP 5.4.5 e disputa real entre um processo CakePHP e o Go no mesmo Redis e Memcached. [Aceite executado](#ip-29--engines-de-lock). |
| IP-30 | Verificado | `logging.LineHandler` (linha do DefaultFormatter, data `Y-m-d H:i:s`, nível PSR-3 minúsculo, interpolação de `{chave}`), `RotatingFile` (rotação por tamanho com `size`/`rotate` e padrões de 10 MB e 10 arquivos, segura entre processos), `Console` com cor automática, `Memory` (ArrayLog) e `Syslog` (RFC 3164 local ou rede, prioridade pelo nível). O projeto gerado aceita `engine` file, console, syslog, memory e off, `size`, `rotate`, `format` default/json/text e `color`. [Aceite executado](#ip-30--engines-de-log). |
| IP-31 | Verificado | `mailer.SMTP` com `AuthType` PLAIN, LOGIN ou XOAUTH2 e a escolha do Cake (o configurado, senão o primeiro anunciado; sem anúncio, PLAIN e depois LOGIN), `mailer.Sendmail` como equivalente ao `MailTransport`, laboratório `smtptest` com AUTH. O projeto gerado aceita `auth_type` (também `?authType=` na URL) e o motor `mail`. Perfis, cabeçalhos, codificação, anexos, HTML e texto, debug e transportes próprios já tinham aceite nos comparadores `--configuracao-email` e `--mailer`. [Aceite executado](#ip-31--autenticação-smtp-e-transporte-local). |
| IP-32 | Em andamento | Fechar i18n e Chronos. Comparar resolução de locale, fallback, domínios, contexto, plural, interpolação, datas/horas, semanas, intervalos, calendário, DST, formatação/parse de números, moedas e fusos. Estender extração aos templates com comentários, domínios e atualização de `.po`/`.pot`. |
| IP-33 | Verificado | Coleções tipadas com agrupamento/indexação, combinação, ordenação estável, agregação, janelas, reuso/materialização, árvores e cursores ORM. Comparação de operações centrais e aninhadas com CakePHP, testes de vazios, colisões, parada antecipada e erros. Chaves PHP usam mapas/pares tipados, não coerções dinâmicas. [Aceite](#ip-33--coleções-aninhadas-e-cursores). |
| IP-34 | Em andamento | Fechar utilitários de aplicação: caminhos de dados (`Hash`), inflexão, texto/Unicode, comparação, UUID, serialização/XML e funções de segurança disponíveis no núcleo. Registrar equivalentes por símbolo ou família quando a biblioteca padrão Go já resolve a tarefa. |
| IP-35 | Em andamento | Fechar configuração, container e eventos. Comparar serviços compartilhados/transientes, factories, escopos, tags e extensões documentadas, substituição em testes, registro e introspecção, ordem de callbacks, resultado e interrupção. Validar pontos de extensão do framework e dos plugins. |

### Desenvolvimento, Bake e Debug Kit

| ID | Estado | Trabalho e critério de aceite |
| --- | --- | --- |
| IP-36 | Verificado | `bake model`, `bake controller`, `bake template`, `bake fixture` e `bake all` geram cada parte isolada ou todas; sem tabela listam as tabelas como o `TableScanner` (sem sessões, i18n e tabelas `vereda_*`), e `all` no lugar do nome ou `bake all --everything` geram o banco inteiro, pulando tabelas de junção sem `id`. `--count` define as linhas da fixture, `--connection` o perfil lido. O projeto gerado registra o bake com os drivers e `datasources` da aplicação, monta as rotas geradas no `Router` (`web.Mux`) sobre a conexão da requisição (`orm.ContextQueryer`) e traz `bakedApp` para os testes gerados. Campos incomuns seguem o `control()` do Cake (textarea, checkbox, number, opcional sem `required`) e `created`/`modified` viram `Timestamp`. [Aceite executado](#ip-36--bake-de-models-controllers-templates-e-fixtures). |
| IP-37 | Em andamento | Geradores independentes e comando test implementados inicialmente; migration, migration_diff, migration_snapshot e seed integrados, incluindo criação específica por dialeto e precisão temporal com aplicação/rollback real. Restam variantes de behavior, cell, command_helper, component, enum, form, helper, mailer, middleware, plugin, test, command e opções/comparações diretas dos geradores. Cada saída deve compilar, exercitar o ponto de extensão e incluir teste quando o Bake de referência o gera. |
| IP-38 | Em andamento | Fechar personalização do Bake. Comparar seleção de tema/templates, opções, escopo, nomes, regeneração parcial, confirmação de sobrescrita, extensões de comandos e geração automatizada sem interação. |
| IP-39 | Em andamento | Inspector local com histórico correlacionado, métricas de SQL/cache/log/e-mail/sessão/renderização, inventário de ambiente/arquivos/pacotes/plugins/rotas e configuração, storage opcional e diagnósticos explícitos (depreciações e variáveis). Restam variantes avançadas, comparação direta com DebugKit e aceite das diferenças de privacidade e integração. |
| IP-40 | Em andamento | Completar TestSuite e o workflow instalado de teste. Demonstrar fixtures, seleção de bases, teste HTTP/CLI, mocks e pontos de substituição, headers/sessão/cookies/forms/uploads, inspeção de eventos/logs/e-mails, asserções, filtros e relatórios/cobertura quando oferecidos pelo runner. Mapear para `testing`, `httptest`, `go test` e helpers do Vereda. |
| IP-41 | Verificado | O esqueleto documenta `go tool vereda check` e o modo `--fix`, com `gofmt`, `go vet` e `go test`, escopo por pacote e código de saída. [Aceite executado](#ip-41--checagem-da-aplicação). |

### Fechamento da cobertura

| ID | Estado | Trabalho e critério de aceite |
| --- | --- | --- |
| IP-42 | Em andamento | Congelar uma referência reproduzível com lock das dependências, manifesto do esqueleto e inventário de comandos e opções em modo padrão e produção. Listar as APIs públicas suportadas e pontos de extensão do núcleo e dos plugins instalados. Comparar também ferramentas instaladas mas habilitadas sob condição, assets e configuração de amostra. Atribuir cada capacidade a um ID deste roteiro; abrir itens para as diferenças descobertas. [Inventário executado](#ip-42--referência-congelada). |
| IP-43 | Em andamento | Manter evidência por capacidade, com fonte upstream fixada, trecho PHP lado a lado com Go, ambiente, teste reproduzível, resultado e status. Um equivalente da biblioteca padrão precisa de exemplo de uso e teste quando ele sustenta uma afirmação de cobertura. Cobrir variantes configuráveis, erros e diferenças por dialeto conforme o contrato upstream. Exigir zero lacunas e zero casos sem evidência no inventário antes de declarar paridade integral. |
| IP-44 | Em andamento | Repetir o fluxo de instalação em ambiente limpo com artefatos versionados e rodar a comparação completa. Cobrir esqueleto, CLI, desenvolvimento, execução em produção e CRUD gerado. Usar SQLite em memória para feedback rápido e serviços reais fictícios para os quatro bancos, SMTP e engines externas nos cenários aplicáveis. Registrar a versão verificada e o comando de reprodução de cada suíte. |

## Ordem de execução

1. Capturar o manifesto e o inventário de IP-42. Em paralelo com o inventário, IP-01 a IP-04 oferecem um fluxo limpo para rodar os primeiros testes da instalação.
2. Completar PostgreSQL, contratos de schema e conexões (IP-17 a IP-19 e IP-25). Esses contratos alimentam migrations, seeds e Bake.
3. Avançar nos fluxos verticais de aplicação, do HTTP à persistência e às views. Fechar plugins antes da aceitação final de assets, Bake e templates por plugin.
4. Fechar ferramentas do ambiente de desenvolvimento e serviços externos com fixtures. Registrar a evidência IP-43 em cada entrega e executar IP-44 na versão candidata.

O número de IDs representa frentes de trabalho. Cada frente pode gerar subtarefas quando opções, métodos ou pontos de extensão do inventário forem comparados. As 38 entregas anteriores entram como evidência nos casos que já cobrem.

## Evidências desta implementação

### IP-01 e IP-02 · Aplicação gerada

O `bake project` passou a gerar um layout HTML, a view `Pages/home`, páginas de erro e CSS incluídos no executável. A página inicial oferece JSON quando solicitado por `Accept: application/json`. `APP_DEBUG` prevalece sobre o arquivo de configuração e desativa a página de demonstração em produção.

O teste HTTP comparou a aplicação recém-gerada com o esqueleto CakePHP, usando `scripts/comparar-artigos.py --instalacao-padrao desenvolvimento --go <porta> --cake <porta>` com `APP_DEBUG=true`, `DEBUG=true` e `DATABASE_URL=sqlite://localhost/:memory:` na referência CakePHP. Passaram a página inicial em HTML, o CSS local, `/pages/home` e o 404 de rota desconhecida. A variante `--instalacao-padrao producao` conferiu o 404 da página de demonstração nos dois caminhos com debug desligado.

`validar-modulo.py` instalou o gerador pela pseudoversão local `v0.0.0-20261204033153-944461c6d59b`, usando um cache de módulos novo. O consumidor externo resolveu a versão sem `replace`. O aplicativo gerado fora do checkout passou nos testes e executou o comando `hello`. O proxy de teste disponibiliza também o metadado `@latest` consultado pelo `go install`.

O projeto gerado aplica padrões, `config/app.json`, `config/app_local.json`, `config/.env` e o ambiente do processo, nessa ordem. Apenas o primeiro JSON é obrigatório. O Bake fornece exemplos para os dois arquivos locais e os inclui no `.gitignore`. O teste HTTP `TestAmbienteSemVazamentoEntreAplicacoes` alterna produção, desenvolvimento e produção no mesmo processo. Confere a ausência do JSON obrigatório, o arquivo local opcional, a precedência das camadas e a rejeição de `APP_DEBUG` inválido sem expor seu valor.

O leitor `config.LocalEnv` expande referências às chaves anteriores do arquivo antes de consultar o ambiente, como o loader da referência com `skipExisting('putenv')`. O processo permanece inalterado. `python scripts/comparar-artigos.py --dotenv --console-cake $dev` compara 12 casos com o loader da instalação limpa. Inclui comentários, `export`, aspas, escapes, valores vazios, booleanos, números, substituições, atribuição de padrões e rejeição de referências ausentes, chaves inválidas e aspas abertas. Para preservar zeros iniciais, use aspas. O booleano falso vira uma string vazia e desativa o debug.

Em 13/12/2026, `validar-modulo.py` instalou a pseudoversão local `v0.0.0-20261213181557-7a066ddaeea4` em cache novo, sem `replace`. Passaram os testes do projeto gerado e as comparações de .env, logs, cache, e-mail, conexões, locale e sessões em arquivo, banco, cache e motor customizado. As seções abaixo detalham os serviços.

O esqueleto também passou a gerar layouts Ajax e de erro, a view de e-mail nos formatos HTML e texto e os cinco elementos Flash. `view.Config.Layouts` seleciona o layout por página. O servidor usa o layout Ajax quando recebe `X-Requested-With: XMLHttpRequest`, e serve arquivos regulares do `webroot` embutido. `--views-padrao` comparou o fragmento Ajax, as cinco variantes Flash com texto escapado, o assunto e corpo dos e-mails e os erros HTML 400/500 contra o CakePHP 5.4.5. O teste Go também conferiu o consumo do cookie Flash após a página seguinte.

`--schemas-padrao` executou o DDL original do CakePHP no MySQL e o DDL gerado no SQLite em memória, no MySQL e no SQL Server. Todos preservaram os bytes da sessão e o vencimento, aceitaram duas traduções em locales distintos e rejeitaram a duplicata da chave composta. As bases temporárias criadas pela comparação foram removidas ao final. Os scripts em `config/schema/<dialeto>` são opcionais. A sessão SQL passou a usar `sessions` quando o desenvolvedor seleciona o motor de banco.

O projeto gerado oferece `translatedFields(ctx, model, id, originalLocale)` para ler registros da tabela opcional `i18n` na conexão `default`. A action escolhe os campos que aplica à struct. O idioma original dispensa a consulta. O teste `TestTraducoesDeRegistro` usa o DDL gerado e compara o resultado com o `TranslateBehavior` do CakePHP 5.4.5 configurado com `EavStrategy` em SQLite. Os casos distinguem tradução vazia, nula e ausente, separam modelos e IDs e cobrem `pt_BR`, `en_US` e `fr_FR`. Os catálogos de mensagens da interface continuam independentes.

A regressão `--detalhe --html` do CMS passou nas bases fictícias `vereda_teste_12c2f1623f84` (SQL Server 2025) e `vereda_teste_bccb7b0b0215` (MySQL 8.4.13). O roteiro de comparação conferiu listagem, slug, paginação, negociação HTML/JSON e navegação da ficha da tag.

Em 13/12/2026, `validar-modulo.py --console-cake` confirmou a instalação da pseudoversão local `v0.0.0-20261213180507-c9c788b688e3` em cache novo, sem `replace`. Passaram o consumidor externo, a CLI, os testes do projeto gerado, traduções EAV, views, schemas, proteção de formulário, logs, cache, e-mail, conexões, locale e os quatro motores de sessão. O binário compilado nesse projeto também passou em `--instalacao-padrao desenvolvimento` e `--instalacao-padrao producao` contra a referência limpa. Para repetir, use a revisão que contém as alterações no comando abaixo.

`validar-modulo.py --revision bd40bf131c2c6a0de88cd2d4de7526e4e50085b4 --console-cake <instalação>` executou os dois comparadores no projeto novo gerado pela pseudoversão local `v0.0.0-20261204091406-bd40bf131c2c`, sem `replace` e com cache de módulos externo ao checkout.

```powershell
go run ./cmd/vereda bake project $projeto --module example.com/demo --replace (Get-Location).Path
go -C $projeto mod tidy
python scripts/comparar-artigos.py --views-padrao $projeto --console-cake $dev
python scripts/comparar-artigos.py --traducoes-registro $projeto --console-cake $dev
python scripts/comparar-artigos.py --schemas-padrao $projeto --console-cake $dev
python scripts/validar-modulo.py --revision <commit> --console-cake $dev
```

### IP-02 · Configuração de logs

O Bake prepara `debug`, `error` e `queries` em `logs/`. Os perfis locais preservam os campos da camada anterior que não forem redefinidos. `APP_LOG_DIR` e `APP_LOG_REQUESTS` seguem a precedência `.env` e processo. Os testes do app gerado conferiram configuração inválida, destinos distintos em desenvolvimento e produção, perfil desativado, correlação entre a linha HTTP e o erro, e máscara de credenciais na query string. Os recursos de log fecham no fim do servidor.

`python scripts/comparar-artigos.py --configuracao-logs $projeto --console-cake $dev` conferiu a distribuição dos oito níveis, dos escopos padrão e de um perfil que recebe todos os escopos. A referência usa a configuração de `FileLog` do CakePHP 5.4.5 com os nomes HTTP, e os dois lados executam uma consulta SQLite em memória com logging habilitado explicitamente no comparador. O registro de SQL no Go é opt-in via `orm.LogQueries`. Rotação, retenção e destinos adicionais seguem no IP-30.

### IP-02 · Cache da aplicação

O projeto gerado cria um `cache.Registry` por aplicação e o disponibiliza às actions. Os perfis podem usar arquivos, memória ou `null`. `APP_CACHE_DIR` escolhe a pasta base, e cada perfil pode definir pasta, duração, prefixo e grupos. As camadas JSON podem modificar campos de um perfil, e os testes do esqueleto conferiram a precedência de ambiente, configurações inválidas, isolamento em memória e uso em requisições sucessivas.

`python scripts/comparar-artigos.py --configuracao-cache $projeto --console-cake $dev` comparou com CakePHP 5.4.5 a duração dos três perfis iniciais em desenvolvimento e produção, expiração, leitura em arquivo por outra instância, prefixos e invalidação de grupo. Também conferiu o cache em memória e o equivalente a `NullEngine`. Os perfis `_vereda_model_` e `_vereda_translations_` correspondem aos perfis de esquema e tradução do Cake. Sua integração com consumidores de esquema e tradução do esqueleto acompanha a configuração desses serviços.

### IP-02 · E-mail

O Bake gera perfis de mensagem e transportes nomeados. A action obtém o perfil da aplicação pelo contexto e pode usar os templates incluídos. A configuração da mensagem cobre remetente, destinatários, resposta, assunto, cabeçalhos e layout. `APP_EMAIL_FROM`, `APP_EMAIL_TRANSPORT` e `APP_EMAIL_TRANSPORT_URL` seguem a precedência de configuração. Os testes do projeto gerado conferiram o envio de texto e HTML, configuração inválida, ausência de credenciais nos diagnósticos e isolamento entre debug e produção.

`python scripts/comparar-artigos.py --configuracao-email $projeto --console-cake $dev` selecionou o SMTP por URL nas duas aplicações, entregou as mensagens de um perfil nomeado ao mesmo laboratório em `127.0.0.1` e conferiu envelope, cabeçalhos, corpo, Bcc e recusa de destinatário. A referência CakePHP 5.4.5 recebeu um certificado de teste para inicializar seu contexto, e a sessão SMTP local operou em texto puro. Na ausência de configuração explícita, o esqueleto Go usa debug em desenvolvimento e devolve erro de envio em produção. O equivalente ao transporte de e-mail local do PHP e os demais protocolos de autenticação ficam no IP-31.

### IP-02 · Conexões de banco

O projeto gerado abre as fontes de `datasources` no bootstrap e disponibiliza pool, dialeto e executor do ORM às actions. Cada perfil pode configurar DSN via ambiente, limites do pool e logging de SQL. `database`, `APP_DB_DRIVER` e `APP_DB_DSN` continuam configurando `default`. Sessões SQL podem escolher um perfil, usam o mesmo pool da aplicação e encerram a coleta antes de fechá-lo.

`python scripts/comparar-artigos.py --configuracao-bancos $projeto --console-cake $dev` comparou a seleção pelo nome, a reutilização da conexão e o isolamento de duas bases SQLite em memória com `ConnectionManager` do CakePHP 5.4.5. Os testes Go conferiram precedência, sessão e action no mesmo pool, encerramento e diagnóstico sem expor o DSN. A regressão de sessão passou com Go em SQL Server 2025 (`vereda_teste_f5836f2cfb05`) e MySQL 8.4.13 (`vereda_teste_d92cb832bf28`) e a referência em SQLite. O aceite de aliases, tipos, schema e transações segue no IP-18.

### IP-02 · Locale e cache de esquema

O projeto gerado configura idioma, fallback, fuso e diretório de catálogos. As actions têm acesso ao tradutor e ao fuso da requisição. Os templates recebem `locale` e `translate`. O perfil `_vereda_translations_` reaproveita a leitura dos catálogos. Cada conexão expõe um `Schema` que recebe o perfil `_vereda_model_` com chaves isoladas por conexão. O teste local conferiu precedência, configuração inválida, atualização dos arquivos e reaproveitamento dos catálogos.

`--configuracao-locale` confrontou gettext, números e fuso em en_US/UTC e pt_BR/America/Sao_Paulo com o CakePHP 5.4.5. `--configuracao-bancos` conferiu nome, dados e cache de esquema nas duas conexões em SQLite. Os perfis ainda precisam ser conferidos nas demais variantes do bootstrap.

### IP-25 · Regras de atualização de chaves estrangeiras

A opção `schema.ForeignKey.OnUpdate` implementa o equivalente a `on_update` de [Migrations 5.2.6, Table::addForeignKey](https://github.com/cakephp/migrations/blob/5.2.6/src/Db/Table.php). O DDL de criação e adição de chaves emite a regra, e a introspecção lê as ações de atualização nos quatro catálogos. O diff normaliza a ausência da regra e NO ACTION explícito para evitar alterações redundantes. No MySQL, use NO ACTION no lugar de RESTRICT (equivalentes no InnoDB); SET DEFAULT não é suportado pelo InnoDB. O SQL Server não aceita RESTRICT.

Testes acrescentados: `go test ./schema` (DDL, regras inválidas, diff e reversibilidade) e `go -C examples/cms test ./migrations -run TestForeignKeyOnUpdateSQLite` (cascata de atualização, restrição de exclusão, introspecção e snapshot). **Execução confirmada**: os dois comandos passaram no [GitHub Actions, execução 49189229786](https://github.com/gabrielsouto/vereda/actions/runs/49189229786), sobre o commit `5f3a365`. Ainda falta conferir os catálogos dos outros três bancos em serviços reais e comparar a operação com o CakePHP. O IP-25 continua em andamento; não é aceite completo.

### IP-25 · Recriação controlada de tabelas SQLite

`schema.RebuildSQLiteTable(before, after)` recebe duas definições completas de uma mesma tabela e monta uma migration reversível: cria uma tabela auxiliar, copia todas as colunas, remove a original, renomeia a auxiliar e restaura os índices declarados. Não altera nomes, conjunto de colunas nem identidade/chave primária. O runner executa a sequência em uma transação. A operação recusa chaves estrangeiras que apontam para a tabela (inclusive autorreferências), triggers próprios e índices que não estejam na definição de origem, para evitar exclusões em cascata e perda silenciosa de estruturas. Use apenas para tabelas integralmente descritas pelo modelo `schema.Table`, sem recursos de DDL que ele ainda não representa. O banco valida nulabilidade e aplica sua afinidade de tipos; uma conversão de tipo não é necessariamente reversível sem perda de representação. `ChangeColumn` e `Diff` continuam sem recriar implicitamente a tabela. A nova API `DiffForDialect(migrate.SQLite, before, after)` escolhe a recriação para mudanças compatíveis de tipo, nulabilidade e FK, recusa referências de entrada declaradas e exige etapas separadas para criação/remoção de outras tabelas. O DDL de origem deve coincidir exatamente com o emitido pelo Vereda, uma restrição deliberada para impedir perda silenciosa de CHECK, COLLATE, AUTOINCREMENT, índices de expressão e outros recursos ainda não modelados; schemas externos precisam de uma migration específica. Os novos testes de diff e DDL divergente passaram no [GitHub Actions, execução 49190274744](https://github.com/gabrielsouto/vereda/actions/runs/49190274744), commit `dffe032`.

Testes acrescentados: `go test ./schema -run TestRebuildSQLite` e `go -C examples/cms test ./migrations -run TestRebuildSQLite`, cobrindo DDL, preservação de registros e índices, Up/Down, falha com rollback e recusa de referência de entrada com CASCADE. Os testes da primeira versão passaram no [GitHub Actions, execução 49189565806](https://github.com/gabrielsouto/vereda/actions/runs/49189565806), commit `0cafa5d`. A proteção foi ampliada para detectar colunas extras/ausentes, defaults, colunas ocultas/geradas, tabelas STRICT/WITHOUT ROWID, índices parciais, triggers temporários e violações de FK mesmo com foreign_keys desligado. Os novos testes dessas guardas passaram no [GitHub Actions, execução 49189707086](https://github.com/gabrielsouto/vereda/actions/runs/49189707086), commit `b2eae36`. O confronto com Migrations 5.2.6 também está pendente. IP-25 permanece em andamento.

### IP-18 e IP-19 · Tipos e parâmetros do ORM

`orm.UUID` valida e normaliza UUIDs textuais, implementando Scanner/Valuer (para SQL NULL, use ponteiro). `orm.JSONValue` preserva documentos JSON e números grandes sem passar por float64, distingue SQL NULL de JSON null e copia os buffers do driver. A representação binária específica de UUID de cada driver ainda precisa de comparações de integração; a API atual usa texto.

O adaptador MySQL `orm.Positional` agora distingue binds nomeados de texto entre aspas, identificadores com crases, comentários e variáveis de sistema `@@`. Repetições preservam a ordem dos valores. Recusa mistura de binds nomeados e `?` e consultas com aspas/comentários não terminados. O lexer adota o modo SQL padrão do MySQL; modos ANSI_QUOTES/NO_BACKSLASH_ESCAPES e parâmetros em comentários executáveis ainda precisam de análise separada. Consultas com binds posicionais nativos passam sem reescrita.

Testes: `go test ./orm`, integrado ao workflow Schema tests. O comparador PostgreSQL foi ampliado com UUID textual, JSONB com inteiro grande e null, bytea, decimal exato, timestamp com fuso/microssegundos e ON UPDATE CASCADE. O workflow PostgreSQL parity instala o esqueleto CakePHP com o lock versionado, gera um projeto Go fora do checkout e executa `--postgres-padrao` contra um PostgreSQL 17 descartável. Os testes de schema, ORM e integração SQLite passaram na [execução 49190426364](https://github.com/gabrielsouto/vereda/actions/runs/49190426364), commit `012ec7a`. A comparação ampliada PostgreSQL passou na [execução 49190604159](https://github.com/gabrielsouto/vereda/actions/runs/49190604159), commit `19b7402`, incluindo UUID, JSONB, binário, decimal, microssegundos com fuso e ON UPDATE CASCADE. IP-18 e IP-19 estão em andamento; faltam os critérios de aceite integral.

### IP-18 · Savepoints

`orm.WithSavepoint(ctx, tx, dialect, work)` executa uma etapa em uma transação já aberta, como os savepoints de Cake Database Connection. Não aceita um pool (evita usar conexões físicas diferentes), aceita transações com os wrappers de bind e log, atribui nomes internos únicos e desfaz a etapa em erro/panic, preservando a transação externa. SQLite, PostgreSQL e MySQL usam SAVEPOINT/ROLLBACK TO/RELEASE; SQL Server usa SAVE TRANSACTION/ROLLBACK TRANSACTION e não tem RELEASE. Transações tornadas irrecuperáveis pelo banco, DDL com commit implícito e uso concorrente da mesma transação estão fora desse contrato.

Testes acrescentados: `go -C examples/cms test ./migrations -run TestSavepoint` (SQLite, sucesso/erro/aninhamento/panic/recusa de pool), e cenário de recuperação de uma transação PostgreSQL após violação de chave primária no comparador `--postgres-padrao`. Os testes SQLite passaram na [execução 49190765457](https://github.com/gabrielsouto/vereda/actions/runs/49190765457), commit `ebffd93`. A recuperação após violação de PK passou na [execução PostgreSQL 49190765466](https://github.com/gabrielsouto/vereda/actions/runs/49190765466), commit `ebffd93`. A comparação direta dos savepoints com o CakePHP e a execução nos outros bancos permanecem necessárias.

### IP-19 · CTEs, janelas e condições compostas

`SelectQuery.WithCTE` declara CTEs não recursivas e colunas opcionais; mantém os parâmetros na ordem textual e posiciona WITH fora da subconsulta de contagem da paginação, necessário no SQL Server. CTEs aninhadas devem ser elevadas ao SELECT externo. `WindowSpec`, `RowNumber`, `Rank`, `DenseRank` e `Over` oferecem PARTITION BY, ORDER BY e frames ROWS com limites relativos ou ilimitados. Ainda não cobrem janelas nomeadas, RANGE/GROUPS, EXCLUDE e CTE recursiva.

`Between`, `NotIn`, `InSubquery`, `TupleEq` e `TupleIn` complementam os filtros. As tuplas expandem para AND/OR parametrizados, evitando a sintaxe de row values indisponível no SQL Server e preservando a lógica de NULL. As referências são [QueryExpression](https://github.com/cakephp/cakephp/blob/5.4.5/src/Database/Expression/QueryExpression.php) e [WindowExpression](https://github.com/cakephp/cakephp/blob/5.4.5/src/Database/Expression/WindowExpression.php). Testes de SQL e argumentos e integração SQLite (incluindo paginação e janela) passaram na [execução 49191001382](https://github.com/gabrielsouto/vereda/actions/runs/49191001382), commit `1b459fe`. O comparador PostgreSQL passou a executar também `CommonTableExpression`, `FunctionsBuilder::rowNumber/sum`, `QueryExpression::between` e `TupleComparison` na referência CakePHP, confrontando os resultados com o builder Go. A comparação ampliada passou na [execução 49191275930](https://github.com/gabrielsouto/vereda/actions/runs/49191275930), commit `cd1742a`.

### IP-17, IP-18, IP-19 e IP-25 · Regressão MySQL e SQL Server

O workflow Database matrix cria serviços descartáveis MySQL 8.4 e SQL Server 2022 Developer, gera uma aplicação Go fora do checkout e executa `TestDatabaseMatrix` em uma base fictícia `vereda_fixture`. Verifica conexão do esqueleto, DDL, introspecção ON UPDATE/DELETE, execução/rollback de migrations, valores decimais, bind, savepoint, CTE, janela e paginação. Os nomes das tabelas são exclusivos por teste; a fixture recusa bancos com outro nome. Esta é uma regressão Go em bancos reais, não uma comparação direta com CakePHP nesses dois bancos. A versão SQL Server 2025 continua a exigir teste próprio. MySQL 8.4 passou no job da [execução 49191276058](https://github.com/gabrielsouto/vereda/actions/runs/49191276058); a primeira configuração de health check do SQL Server falhou antes dos testes e foi corrigida no commit `fe11efe`. O teste do SQL Server 2022 concluiu com sucesso na [execução 49191359947](https://github.com/gabrielsouto/vereda/actions/runs/49191359947) (passo Generate application and test real database).

### IP-17 · CRUD gerado por CLI em PostgreSQL

O workflow PostgreSQL parity ganhou uma etapa que cria o schema fictício bake_fixture, executa o comando `bake all reviews` dentro do projeto gerado e testa as rotas HTTP sobre a conexão PostgreSQL (não o SQLite padrão dos testes Bake). O cenário confere listagem, criação, edição, validação, exclusão, formulário booleano e os valores persistidos. A etapa Bake and exercise generated CRUD on PostgreSQL passou na [execução 49191506946](https://github.com/gabrielsouto/vereda/actions/runs/49191506946), commit `e710c52`. Não se trata de aceite integral do IP-17.

### IP-17 e IP-25 · PostgreSQL e evolução de esquema

Em PostgreSQL 17.12, `--postgres-padrao` comparou com CakePHP 5.4.5 identidade, colunas, leitura de entidade e rollback de uma gravação. O teste Go também exercitou binds nas queries e transações, introspecção de índice e chave estrangeira, geração pelo Bake, paginação, action HTTP, DDL inicial e sessão SQL. Cada implementação usou seu próprio schema fictício na mesma instância. O teste verificou que a falha de uma migration reverteu seu DDL e não gravou a versão no histórico.

O mesmo comparador executou rename da tabela e da coluna, ampliou a coluna e acrescentou um campo. Comparou o dado preservado e a descrição do novo esquema com a referência. No Go, `Snapshot` e `Diff` emitiram a segunda migration, e o rollback recuperou o esquema anterior. Renames precisam ser declarados explicitamente. O diff cobre as operações modeladas por `schema.Table`, preservando a ordem de criação das dependências entre tabelas. Ainda faltam variantes de catálogo, constraints, opções por dialeto, mudanças de coluna por recriação no SQLite e um fluxo integral de CRUD gerado em PostgreSQL.

```powershell
$env:VEREDA_POSTGRES_TEST_DSN = 'postgres://vereda:vereda-fixture@127.0.0.1:15432/vereda?sslmode=disable'
python scripts/comparar-artigos.py --postgres-padrao $projeto --console-cake $dev --console-php-arg=-d --console-php-arg=extension=pdo_pgsql
```

Use uma base fictícia PostgreSQL já iniciada, com permissão para criar e remover os schemas da comparação.

### IP-41 · Checagem da aplicação

`composer check` passou no esqueleto CakePHP com 9 testes, 23 asserções e o código de estilo selecionado no manifesto. No projeto Go gerado, `go tool vereda check` passou na aplicação limpa, recusou um arquivo de teste sem formatação e aceitou `./cmd/...` enquanto esse arquivo estava fora do escopo. `--fix` formatou o arquivo e passou nos testes. Uma falha intencional de teste num arquivo já formatado retornou código 1. O comando também integra `validar-modulo.py` ao verificar um projeto novo por versão.

### IP-26 · Seleção e histórico de migrations

`scripts/validar-cms.ps1 -Migracoes` conferiu com CakePHP 5.4.5 em SQL Server 2025 e MySQL 8.4.13 o preview da primeira migration, o registro isolado da versão 2 com `mark_migrated --only`, a remoção do registro com `rollback --fake` e aplicação e reversão com alvo. O comparador verificou o esquema e o histórico depois de cada operação, em bases fictícias próprias de cada ferramenta. O teste SQLite em memória verificou que o preview em banco vazio deixa inclusive o histórico intacto e que o modo fake não aplica DDL.

### IP-05 e IP-06 · Plugins

`--escopo-plugins --console-cake <instalação>` comparou a rota de um plugin e o resultado de servir um CSS e solicitar um arquivo ausente. As rotas do plugin Go usam o prefixo do nome e os arquivos do `fs.FS` do plugin usam `/plugins/<nome>/`. O teste Go confere que as dependências são iniciadas primeiro e que um ciclo ou uma dependência ausente bloqueiam a inicialização.

O Bake gera o registro de plugins. O console grava a seleção em `config/plugins.json`, com exclusão mútua durante a edição, e verifica a disponibilidade por ambiente e entrada. Aplicações importam plugins de módulos Go pela resolução normal do Go. Ainda é preciso concluir a comparação dos comandos do CakePHP e os comandos de publicação dos próprios assets.

### IP-02 e IP-11 · Motores de sessão

O projeto gerado mantém o motor em memória por padrão. Com `session.engine` igual a `database`, o servidor abre o driver escolhido em `database`, verifica o schema `sessions` durante o bootstrap e fecha a conexão ao encerrar. A aplicação obtém a sessão tipada pela requisição. O cookie leva só o identificador, usa `HttpOnly` e ativa `Secure` por padrão em produção. O projeto gerado requer Go 1.26 para as versões dos drivers de SQLite, MySQL e SQL Server já usadas no CMS.

O teste Go de uma aplicação nova verificou configuração por ambiente, ausência do schema, leitura por outra conexão, rotação do identificador, falha de gravação sem perda da sessão anterior, revogação e expiração. `--sessao-padrao` comparou com `DatabaseSession` do CakePHP 5.4.5 em SQLite. A mesma sequência Go passou em SQLite, MySQL 8.4.13 (`vereda_teste_f3e1d55e5b2a`) e SQL Server 2025 (`vereda_teste_bd7eca0cdaf0`). O Go ignora registros vencidos na leitura e a API `Purge` remove os registros quando a aplicação a chama. A referência foi conferida após sua coleta de expirados. Cada aplicação mantém seu próprio formato de payload.

```powershell
python scripts/comparar-artigos.py --sessao-padrao $projeto --console-cake $dev
python scripts/comparar-artigos.py --sessao-padrao $projeto --console-cake $dev --motor-sessao file
python scripts/comparar-artigos.py --sessao-padrao $projeto --console-cake $dev --motor-sessao cache
```

O projeto gerado também aceita `session.engine: file` com uma pasta dedicada ou `session.engine: cache` com um nome em `caches`. O perfil em memória dura no processo. Perfis em arquivo permitem compartilhar sessões entre instâncias com a mesma pasta, o mesmo nome de cookie e o mesmo perfil. `web.NewCacheSessionStore` adapta um backend de cache fornecido pela aplicação e separa sessões por namespace. O teste Go confirmou isolamento, expiração, atualização e cancelamento. A leitura ignora arquivos vencidos. O coletor usa o mesmo bloqueio das gravações para consultar o prazo e excluir o arquivo.

`--sessao-padrao --motor-sessao file` comparou com a configuração `cake` de `Cake\Http\Session`, que usa o handler de arquivos do PHP. A variante `--motor-sessao cache` comparou com `CacheSession` sobre o `FileEngine`. Nos dois modos passaram gravação, leitura entre instâncias, atualização, revogação e expiração. O teste inclui uma regressão separada para o motor SQL com SQLite.

O Bake aceita caminho, domínio, `HttpOnly`, `SameSite`, `Partitioned` e vida útil do cookie. A comparação em arquivo confrontou os atributos do cookie emitido em Go com os parâmetros da sessão do CakePHP 5.4.5 em PHP 8.5. Conferiu ainda que `Renew` troca o ID, deixa o antigo inacessível e preserva os dados. O prazo no servidor é preservado pela operação de troca. `Clear` envia a exclusão com caminho e domínio do cookie original. `web.SessionMover` permite que um backend próprio implemente a renovação. Os backends em memória, arquivo, cache e SQL usados pelo esqueleto já a oferecem.

Os arquivos privados usam um bloqueio liberado pelo sistema operacional para coordenar gravação, renovação e revogação entre processos. Os testes concorrentes exigem um único vencedor para o mesmo ID, inclusive em processos independentes no Windows. A comparação dos motores cache e SQL verifica também a renovação de uma sessão Go antes da revogação. O teste passou com o Go em SQLite, MySQL 8.4.13 (`vereda_teste_5d7dde337709`) e SQL Server 2025 (`vereda_teste_e6fe403b008d`) e a referência CakePHP em SQLite.

O servidor gerado coleta sessões vencidas em arquivo, cache e banco em segundo plano. `session.cleanup_seconds` tem padrão de 60 segundos e aceita `0` para desligar. A limpeza termina antes de fechar o banco. O teste do projeto gerado conferiu a remoção física de um arquivo vencido e a preservação de um arquivo ativo sem requisição HTTP. A comparação em modo `file` conferiu esses resultados com `session_gc()` no handler nativo configurado pelo CakePHP 5.4.5. Aplicações podem usar `web.SessionPurger` para coletar sob demanda.

A aplicação gerada pode associar um nome de `session.engine` a uma fábrica em `sessionEngines`. A fábrica recebe `session.options` e controla o armazenamento pelo contrato `web.SessionStore`. O bootstrap do projeto gerado conferiu seleção por ambiente, opções efetivas, falha de abertura e fechamento do recurso. `--sessao-padrao --motor-sessao custom` comparou uma fábrica Go com um handler PHP configurado por `Session.handler.engine` e confirmou leitura entre instâncias, atualização, renovação, expiração, revogação e opções do cookie. O armazenamento Go de teste usa SQLite em memória.

### IP-11 · Proteção de formulários

`web.FormProtection` é montado depois de `web.CSRF`. Em Go a aplicação declara o contrato dos campos no middleware. `Unlocked` permite campos dinâmicos, como `editor.labels`, enquanto `Locked` fixa o valor de um campo. `{{formToken}}` gera o token oculto e `Form.Hidden` gera outros campos ocultos. `OnFailure` personaliza a resposta. A proteção pode ser aplicada às rotas que a exigem. `SessionBinding: session.FormBinding` vincula o token ao identificador de uma sessão ativa no servidor.

`python scripts/comparar-artigos.py --protecao-formulario $projeto --console-cake $dev` compara os campos gerados, POST, PUT, PATCH e DELETE, campo desbloqueado aninhado, campo adicional, campo ausente, valor fixo, mudança de ação e de sessão, token ausente e uma resposta de erro personalizada. Também compara dois formulários com ações iguais e contratos distintos, incluindo a recusa de usar o token de um com os dados do outro, e uma ação desbloqueada. O teste usa SQLite em memória no Go e sessões nativas isoladas no CakePHP 5.4.5. No Cake, `FormHelper` registra os campos do formulário durante a renderização. O middleware Go recebe o contrato da aplicação. Para dois formulários na mesma URL, declare `Forms`, use `{{formTokenFor "nome"}}` no template e consulte `web.SubmittedForm` na action.

### IP-03 · Console da instalação

- O executável gerado responde a `server -H 127.0.0.1 -p <porta>`. A comparação abriu o Vereda e o `bin/cake.php server` em portas próprias no Windows, conferiu a primeira navegação e o CSS, enviou Ctrl+Break e verificou o fechamento das duas portas. O processo Go saiu com código zero. `--servidor-padrao <pasta-gerada>` conferiu `-d` com GET, HEAD, arquivo fora do diretório público e encerramento. O servidor padrão usa `net/http`. Para servir uma raiz PHP separada, `-I` chama o executável `PHP` com o php.ini indicado. O teste conferiu o valor de `precision` na resposta. A opção `-f` chama `FRANKENPHP` e tem precedência sobre `-I`, como no Cake. A comparação no Docker executou os dois consoles com o mesmo FrankenPHP, conferiu o PHP dinâmico e um arquivo estático e verificou o encerramento com SIGINT.
- `--console-aplicacao` confere os nomes e opções dos quatro comandos, ajuda, os três modos de `completion`, erros de uso com diagnóstico no stderr e código 1, `version -v`, `version -q` e a ausência de `benchmark` em produção. `--console-padrao` cobre o gerador. O servidor de teste contou três GETs com relatório e dois silenciosos. Com uma única amostra, ambos os consoles falharam antes da primeira requisição. O Go valida a quantidade antes de calcular o desvio amostral. A API `Execute` distingue falha de uso e falha de execução. `ExecuteCLI` converte ambas para o status do bin/cake.
- `validar-modulo.py` instalou a pseudoversão local `v0.0.0-20261204085901-1c8c3ec9dfc7`, conferiu a versão informada pelo binário e compilou e testou um novo projeto fora do checkout. O console gerado informou a mesma versão da dependência.
- `counterModels` no esqueleto permite registrar as rotinas dos modelos da aplicação. Em bases fictícias do SQL Server 2025 (`vereda_teste_fd28d62b29b1`) e MySQL 8.4.13 (`vereda_teste_c00d01b4cf73`), `-CounterCache` conferiu `Articles` e os contadores total, aberto e prioritário de `EditorialNotes` por associação, página e recomputação completa. A repetição preservou os resultados. `--chave-contador` compara o `CounterCacheBehavior` do Cake com `orm.CounterCache.BindingKey` em SQLite. A chave textual mantém `001` e `1` separados e determina a ordem de paginação. O teste Go também cobre a atualização e o bloqueio na transação.

```powershell
go build -o "$env:TEMP/vereda.exe" ./cmd/vereda
python scripts/comparar-artigos.py --console-padrao "$env:TEMP/vereda.exe" --console-cake $dev
python scripts/comparar-artigos.py --console-aplicacao $projeto --console-cake $dev
python scripts/comparar-artigos.py --servidor-padrao $projeto --console-cake $dev
docker build -t vereda-frankenphp:8.5 reference/cake-standard/frankenphp
python scripts/comparar-artigos.py --frankenphp-padrao $projeto --console-cake $dev
python scripts/comparar-artigos.py --chave-contador --console-cake $dev
.\scripts\validar-cms.ps1 -CounterCache
```

### IP-42 · Referência congelada

Os [manifestos fixados e comandos de reprodução](../reference/cake-standard/README.md) montam o esqueleto em dois diretórios. O gerador de inventário registrou 100 arquivos do esqueleto, 63 comandos de desenvolvimento e 35 comandos na instalação de produção (`--no-dev`, `DEBUG=false`). O levantamento sintático registrou 13.451 declarações públicas ou protegidas em 1.401 arquivos, com os respectivos IDs. A lista é a entrada para a auditoria de equivalência, que ainda precisa detalhar opções, capacidades documentadas e diferenças por aplicação.

### IP-04 · Comandos de manutenção

- `routes generate` passou na comparação por destino da action, parâmetro posicional, fragmento e rota ausente. O teste Go cobre também geração pelo nome. O CLI usa a tabela de rotas registrada no `ServeMux`.
- `i18n init` passou na comparação de bytes do catálogo inicial, recusa de sobrescrita e sobrescrita confirmada. O teste Go cobre também resolver a pasta por plugin, ignorar arquivos que não são `.pot` e rejeitar um código de idioma que escape da pasta de catálogos. `--source` permite escolher a pasta de forma não interativa.
- Em 13/12/2026, `validar-cms.ps1 -CounterCache -Console -Manutencao` passou no SQL Server (`vereda_teste_c56b9342bcb6`) e no MySQL (`vereda_teste_a875568ca02c`). A comparação incluiu `routes` sem subcomando, modo silencioso, erros de uso, invalidação por `clear_all`, seleção de conexão, limpeza de uma tabela e extração e inicialização no plugin Caderno. A extração conferiu seleção por arquivo, exclusão de pasta, união de domínios e omissão das referências.
- A instalação externa sem `replace` de `v0.0.0-20261213185105-aa69eafb4fae` passou em `validar-modulo.py`. O console gerado conferiu as opções de manutenção e a URL de `Pages.display(home)`. O teste SQLite isolou os caches de duas conexões. Resta comparar as variantes de extração do núcleo e de diagnóstico de marcadores com a referência.

`validar-cms.ps1 -Manutencao` passou com CakePHP 5.4.5, SQL Server 2025 (`vereda_teste_29b93ef71ee6`) e MySQL 8.4.13 (`vereda_teste_95eb14241b36`). Além dos dois comandos novos, a rodada conferiu listagem e conferência de rotas, invalidação de cache, cache de esquema e extração de traduções.

```powershell
go -C examples/cms build -o "$env:TEMP/vereda-cms.exe" .
python scripts/comparar-artigos.py --geracao-rotas --servidor-go "$env:TEMP/vereda-cms.exe" --console-cake "$env:LOCALAPPDATA/Vereda/cake-cms"
python scripts/comparar-artigos.py --i18n-init --servidor-go "$env:TEMP/vereda-cms.exe" --console-cake $dev
```

Para `--geracao-rotas`, use o CMS CakePHP de referência com as variáveis fictícias do bootstrap, como descrito no [README](../README.md). O comando apenas monta as rotas. Para `--i18n-init`, `$dev` é a instalação limpa do [procedimento da referência](../reference/cake-standard/README.md).

### IP-15 · Equivalente ao Twig View

O projeto gerado expõe `templates compile all|file|plugin [alvo]`, com os mesmos tipos e alvos de `bin/cake.php twig-view compile`. `--compilacao-templates <projeto> --console-cake $dev` conferiu nos dois lados a compilação de uma página nova, a recusa de página ausente e de sintaxe inválida (código 1), a recusa de `plugin` sem nome e de plugin desconhecido e a compilação completa com `all`. No TwigView o alvo é o nome sem extensão (`Pages/home`), como no Vereda.

O pacote `view` registra `view.Filters` em toda view: os filtros do Twig (`upper`, `lower`, `capitalize`, `title`, `trim`, `length`, `default`, `join`, `first`, `last`, `reverse`, `replace`, `nl2br`, `striptags`, `json_encode`, `number_format`, `abs`, `round`, `raw`), as funções `sprintf` e `__` (com `{0}` como no Cake, traduzida pelo locale da requisição) e os filtros do TwigView para Inflector, Text e Number (`pluralize`, `singularize`, `camelize`, `underscore`, `humanize`, `dasherize`, `tableize`, `classify`, `variable`, `slug`, `truncate`, `tail`, `toList`, `toReadableSize`, `toPercentage`). Em Go o filtro vira pipeline: `{{ items|join(", ") }}` corresponde a `{{.items | join ", "}}`. O pacote `text` ganhou `Underscore`, `Dasherize`, `Humanize`, `Tableize`, `Classify` e `Variable`, com a mesma regra de siglas do Inflector.

`python scripts/comparar-artigos.py --filtros-templates --console-cake $dev` renderiza 39 casos no TwigView do CakePHP 5.4.5 (`reference/cake-standard/twig-filters-fixture.php`) e confere cada saída em `view.TestFiltrosComoTwigView`. Diferença deliberada: o TwigView da instalação não escapa automaticamente, e o `html/template` escapa por contexto toda saída. O teste exige o escape em `escape` e `json_encode` e usa `raw` para HTML confiável. O `truncate` efetivo no TwigView é o da extensão Jasny (`...`), e o Vereda segue esse resultado.

Como no `fetch()` do Cake, uma página que não define `title` recebe o bloco vazio, e o corpo de uma página sem `content` vira o conteúdo do layout. Plugins usam `app.Plugin.Templates`, compilados à parte, e a aplicação estende a view com `view.Config.Helpers`.

```powershell
python scripts/comparar-artigos.py --compilacao-templates $projeto --console-cake $dev
python scripts/comparar-artigos.py --filtros-templates --console-cake $dev
```

### IP-26 e IP-27 · Migrations e seeds no projeto gerado

O pacote `seed` executa seeds declarados como valores Go (`seed.Seed{Name, Dependencies, Idempotent, ShouldExecute, Run}`), cada um na própria transação, e registra a execução em `vereda_seeds` com as mesmas colunas de `cake_seeds` (`plugin`, `seed_name`, `executed_at`). `migrate.Runner` ganhou `Reset` e `Tables`, que removem todas as tabelas da conexão com as chaves estrangeiras desligadas (no SQL Server as constraints são removidas antes, no PostgreSQL usa `CASCADE`) e reaplicam as versões, e `Plugin`, que separa o histórico de cada plugin.

`command.Migrations` e `command.Seeds` registram os comandos com os nomes e opções do plugin Migrations. O `bake project` gera os pacotes `migrations` e `seeds` (equivalentes a `config/Migrations` e `config/Seeds`), em que cada arquivo se registra no `init`, e liga os comandos às conexões de `datasources`. `app.Plugin.Migrations` e `app.Plugin.Seeds` atendem `--plugin`. O CMS ganhou `reset` e os nomes `migrate` e `rollback` no seu comando de migrations.

`python scripts/comparar-artigos.py --seeds-padrao $projeto --console-cake $dev` colocou a mesma migration e o mesmo seed nos dois lados e comparou, em SQLite, o JSON de `migrations status` e `seeds status` e a contagem de linhas depois de cada passo: migrate, recusa e confirmação de `seeds run`, repetição sem e com `--force`, `seeds reset` recusado e confirmado, `--dry-run` (sem gravar, mostrando o INSERT), `--fake`, `migrations reset` e `rollback`. `.\scripts\validar-cms.ps1 -Migracoes` acrescentou `reset` à comparação do CMS e passou em SQL Server 2025 e MySQL 8.4.13 contra CakePHP 5.4.5: o dry-run listou as tabelas, a recusa preservou tudo e a confirmação removeu inclusive uma tabela avulsa ligada por chave estrangeira. Os testes SQLite do CMS cobrem ordem de dependências, ciclo, falha com rollback, histórico por plugin e religamento das chaves estrangeiras. O reset em PostgreSQL ainda não foi exercitado contra a referência.

```powershell
python scripts/comparar-artigos.py --seeds-padrao $projeto --console-cake $dev
.\scripts\validar-cms.ps1 -Migracoes
```

### IP-28 · Engines de cache

`cache-engines-fixture.php` roda o mesmo roteiro (write, read, add existente e novo, readMany, increment em chave nova, increment, decrement, decrement abaixo de zero, deleteMany, miss, grupo antes e depois de `clearGroup`, `clear`, expiração de 1 s) nos engines Array, Apcu, File, Redis, Memcached e Null do CakePHP 5.4.5. Como a instalação local de PHP não tem as extensões, ele roda na imagem `vereda-cake-engines:8.5` (`reference/cake-standard/engines/Dockerfile`, PHP 8.5 com phpredis, memcached e apcu) contra o Redis e o Memcached de laboratório. `TestEnginesComoCake` executa o mesmo roteiro nos backends Go e compara o JSON passo a passo; todos coincidem, inclusive as particularidades: o FileEngine recusa contadores, o Memcached não cria contador ausente e o `decr` para em zero, e o NullEngine informa sucesso no `add`, devolve 1 no increment e 0 no decrement.

Diferença deliberada: o `clear()` do MemcachedEngine usa `Memcached::getAllKeys()`, que no memcached 1.6.46 devolve uma lista incompleta, informa sucesso e deixa a chave. O Vereda lista as chaves com `lru_crawler metadump all` e remove de fato. O APCu é a memória compartilhada pelos workers do PHP-FPM; em Go o processo único já é esse escopo, então o motor `apcu` do projeto gerado é uma `cache.Memory` do processo, comum a todos os perfis e separada pelo prefixo, enquanto `memory` continua isolado por perfil como o ArrayEngine.

`TestContadorConcorrente` incrementa o mesmo contador de 8 goroutines (com conexões distintas no Redis e no Memcached) e confere o total e que só um `Add` grava. No projeto gerado, um perfil sem `fallback` que não conecta vira o motor nulo com aviso, `"fallback": false` devolve o erro e `"fallback": "outro"` usa o motor do outro perfil com prefixo e grupos próprios, como `Cache::_buildEngine()`; erro de configuração nunca cai no fallback.

```powershell
docker build -t vereda-cake-engines:8.5 reference/cake-standard/engines
python scripts/comparar-artigos.py --cache-engines --console-cake $dev
```

### IP-29 · Engines de lock

`lock-engines-fixture.php` usa dois engines de cada tipo do CakePHP 5.4.5 (File, Redis, Memcached, Null) como dois processos e percorre: aquisição, recusa ao segundo titular, `isLocked`, liberação com token alheio, renovação, liberação, segunda liberação, espera curta e espera depois da liberação, `forceRelease` com o titular ainda ativo (renovação e liberação dele depois disso) e um lock de 1 s vencido, com o segundo titular assumindo e o primeiro descobrindo a perda. `TestBackendsComoCake` faz o mesmo com dois `Locker` por backend e compara passo a passo: Redis, Memcached e Null coincidem em tudo, inclusive o Null que sempre adquire e libera.

`TestLockEntreGoECake` põe um processo CakePHP real (no contêiner `vereda-cake-engines:8.5`) e o Go no mesmo lock, com o prefixo `lock_` do Cake: enquanto o Cake segura, o Go vê o lock, não entra, não libera com token alheio e renova com o token do Cake; quando o Cake solta, a espera do Go adquire; com o Go segurando, o `isLocked` e o `acquire` do Cake respondem travado; depois da liberação do Go, o Cake adquire. Passou no Redis e no Memcached.

Diferenças deliberadas no backend de arquivo. O FileLockEngine perde a exclusividade depois da primeira liberação no processo: na aquisição seguinte um segundo titular entra e `isLocked` passa a responder false (reproduzido também num script mínimo). O Vereda mantém a exclusividade e, quando o prazo vence e outro processo assume, o titular antigo recebe false ao renovar e ao liberar em vez de apagar o lock novo. No Windows o arquivo aberto pelo titular não pode ser removido, então `ForceRelease` de um lock de outro processo devolve erro (sem mexer no titular) e um lock vencido só passa adiante quando o processo titular solta ou termina; no Linux e no macOS o comportamento de assumir o lock vencido é o do Cake. Os testes marcam essas diferenças por plataforma.

```powershell
python scripts/comparar-artigos.py --locks-engines --console-cake $dev
```

### IP-30 · Engines de log

`log-engines-fixture.php` executa no CakePHP 5.4.5 o mesmo roteiro de `TestEnginesDeLogComoCake`: os oito níveis no ArrayLog, interpolação de `{user}`, `clear()`, uma linha datada do FileLog, doze linhas num FileLog de 100 bytes com `rotate` 2 (dois girados, as duas linhas finais no arquivo atual e as linhas 7 e 8 no girado mais antigo), cinco linhas com `rotate` 0 (só a última sobra, nenhum girado) e o ConsoleLog com `outputAs` colorido e sem cor. Os dois lados coincidem linha a linha, incluindo os códigos ANSI de cada nível.

Além da referência: `TestRotacaoConcorrente` põe quatro escritores independentes (cada um com seu `RotatingFile`, como processos distintos) no mesmo arquivo de 4 KB e confere que as 800 linhas aparecem uma única vez entre o arquivo atual e os girados. A rotação usa um lock de arquivo ao lado (`.<arquivo>.lock`), confere o tamanho de novo sob o lock, não sobrescreve um girado do mesmo segundo e, no Windows, tenta de novo a abertura durante a janela de compartilhamento do rename. O FileLog do Cake não serializa a rotação e sobrescreve o girado quando duas rotações caem no mesmo segundo. `TestFalhaDeDestino` mostra que um destino com erro não impede os demais e o erro volta ao chamador. `TestSyslog` recebe por UDP uma entrada por linha da mensagem com a prioridade do `$_levelMap` e a facilidade escolhida; o syslog do Cake usa `syslog()` do PHP e não foi capturado para comparação direta.

```powershell
python scripts/comparar-artigos.py --logs-engines --console-cake $dev --console-php $php
```

### IP-31 · Autenticação SMTP e transporte local

`TestAuthComoCake` monta, para cada caso, um laboratório `smtptest` que exige autenticação e registra cada tentativa, e envia uma mensagem pelo `mailer.SMTP`; com `VEREDA_CAKE_PHP` e `VEREDA_CAKE_APP`, `smtp-auth-fixture.php` faz o mesmo envio pelo `SmtpTransport` do CakePHP 5.4.5 contra um laboratório novo. Os oito casos coincidem: anúncio `LOGIN PLAIN` usa PLAIN; só LOGIN usa LOGIN; XOAUTH2 envia o token como `auth=Bearer`; sem anúncio, PLAIN é recusado e LOGIN autentica na mesma sessão; `authType` LOGIN e XOAUTH2 configurados prevalecem sobre o anúncio; senha errada e token inválido (com o desafio JSON do XOAUTH2 respondido em branco) não entregam.

O `net/smtp` encerra a sessão quando um AUTH falha, o que impediria o recuo de PLAIN para LOGIN; o Vereda conduz a troca pela conexão de texto do cliente e mantém a sessão. Diferença deliberada: como o `smtp.PlainAuth`, o Vereda só envia credenciais por TLS ou para localhost, em qualquer mecanismo; o Cake envia em texto puro para qualquer host.

`mailer.Sendmail` é o equivalente ao `MailTransport`: o PHP entrega a `mail()`, que chama o `sendmail_path` (`sendmail -t -i`). O Vereda chama o sendmail com `-i -f <remetente>`, as opções extras e os destinatários como argumentos, inclusive Bcc, que não aparece nos cabeçalhos. `TestSendmail` usa o próprio binário de teste como sendmail e confere argumentos, mensagem e o erro com a saída do programa.

```powershell
python scripts/comparar-artigos.py --smtp-auth --console-cake $dev --console-php $php
```

### IP-36 · Bake de models, controllers, templates e fixtures

`TestPartesDoBake` confere que cada comando gera só os seus arquivos, com o comando no cabeçalho (`Code generated by "bake model tags"`), e que `bake all` gera as dez saídas: entidade, Table, controller, rotas, quatro templates, fixture e teste. `TestComandosDeTabela` usa um banco simulado: `bake model` sem argumento lista as tabelas; `bake controller tags` não toca no model; `bake model all` e `bake all --everything` percorrem todas as tabelas, pulam a de junção sem `id` e mantêm os arquivos existentes; `--count 0`, tabela inexistente e tabela sem `id` nomeada falham com mensagem.

A fixture segue o `_generateRecords` do `FixtureCommand` do Cake 5: inteiros `i+1`, booleanos verdadeiros, strings `Lorem ipsum dolor sit amet` cortadas ao tamanho menos 2, o parágrafo longo em colunas `text` e a data do momento da geração em colunas de data. Ela vira `fixture/<tabela>.go`, com `<Tabela>Records` e uma `testsuite.Fixture` construída por `testsuite.Records`, que aceita `id` explícito também no SQL Server (`IDENTITY_INSERT`, como as fixtures do Cake).

`TestProjetoComandoTemplateLocalERegeneracao` cria um projeto com `bake project`, uma migration com `VARCHAR(40)`, `TEXT`, `BOOLEAN`, `INTEGER`, `DATE`, `created` e `modified` e uma tabela de junção, aplica com `go run . migrations migrate` e usa o bake da própria aplicação: `bake model`, `bake model tags`, `bake fixture tags --count 2` e `bake all --everything`. Depois roda `go vet` e o teste gerado (`TestTagsBaked`: lista, criação, visualização, edição, erro de validação e exclusão pela aplicação inteira sobre SQLite) e um teste que carrega a fixture gerada com `testsuite.WithFixtures`. O teste revelou campos que o gerador tratava mal e que foram corrigidos: booleano enviado como `1` era recusado (agora `validation.Field[bool]` aceita `true`, `false`, `1` e `0`, como a regra `boolean()`), `TEXT` virava campo obrigatório com `maxlength="0"`, inteiros e booleanos usavam campo de texto e `created`/`modified` entravam no formulário.

`TestControlesDoBakeComoCake` compara os campos do formulário gerado com o `FormHelper::control()` do CakePHP 5.4.5 (`bake-controls-fixture.php`), vazios e preenchidos: texto obrigatório e opcional, textarea obrigatório e opcional, checkbox com o oculto `0`, number obrigatório e opcional. Atributos são comparados sem ordem. Diferença deliberada: o Vereda não gera os atributos de validação por JavaScript inline (`data-validity-message`, `oninvalid`, `oninput`); o `required` nativo continua. Colunas de data usam campo de texto, não `datetime-local`. A visualização mostra booleanos como Sim e Não, como o `__('Yes')` do Cake.

O CRUD de Tags do CMS continua com o HTML conferido pelo comparador `--bake`; mudaram só a assinatura das rotas geradas (`web.Mux`) e o auxiliar de teste (`bakedApp`). A introspecção de MySQL, SQL Server e PostgreSQL continua a dos aceites anteriores; os testes gerados rodam sobre SQLite.

```powershell
python scripts/comparar-artigos.py --bake-controles --console-cake $dev --console-php $php
go test ./bake ./view ./testsuite ./validation
```

### IP-33 · Operações tipadas de coleção

A API `collection` acrescenta Filter/Reject, Skip, Unique/UniqueBy, Append, FlatMap (expansão tipada de um nível), Chunk, Window (janelas completas com passo explícito), SortBy estável, Materialize, First/Last, Any/Every/Contains, Count/CountBy, SumOf, AvgOf/MedianOf, MinBy/MaxBy. A referência é CollectionTrait do CakePHP 5.4.5. As variantes Go usam callbacks tipados e `iter.Seq2[T,error]` em vez de caminhos PHP dinâmicos; os mapas não prometem ordem entre chaves; médias e medianas usam float64. Operações preguiçosas respeitam interrupção e erros, e materialização só publica resultado completo. Testes de vazios, estabilidade, duplicatas, consumo parcial, janelas e erros em `go test ./collection`, agora incluído no CI. Os testes Go passaram na [execução 49191763822](https://github.com/gabrielsouto/vereda/actions/runs/49191763822), commit `b15a690`. O comparador `collection-fixture.php` acrescenta evidência direta de operações e vazios do CakePHP 5.4.5 e o Vereda ganha Zip/ZipWith (até a menor origem, fechando os iteradores). A comparação ampliada ainda aguarda execução; demais variantes pendentes.

### IP-37 · Geradores independentes

A CLI Bake registra behavior, cell, command_helper, component, enum, form, helper, mailer, middleware e plugin; `bake test <tabela>` usa a parte de teste HTTP do CRUD. Os geradores independentes aceitam nomes snake_case, `--dir`, `--force`, `--update` e templates locais. Enum aceita `--values` (lista de casos). Cada gerador produz código e teste do ponto de extensão real, com fragmentos/templates adicionais para Cell e Mailer. O registro na aplicação é explícito, evitando modificar código editado; plugins são pacotes compilados, não carregamento PHP dinâmico. Workflow Bake extensions gera um projeto e testa as saídas. O workflow passou na [execução 49191999356](https://github.com/gabrielsouto/vereda/actions/runs/49191999356), commit `d41ad2c`. Ainda faltam variantes de opções e comparação direta com o Bake de referência.

### IP-25 e IP-37 · Geração de migrations e seeds

`bake migration <nome> --table <tabela> --columns title:string:80,price:decimal?:10:2 --version <n>` gera criação de tabela reversível e portável. `bake seed <nome> --sql <comando>` gera seed registrado, sem exportar dados do banco. O esqueleto mantém `Register` e acrescenta `RegisterChecked` para propagar erros da geração de DDL; projetos antigos precisam atualizar esse arquivo antes de gerar. `bake migration_snapshot <nome>` gera uma migration inicial e JSON de origem (use `--connection`/`--tables`); `bake migration_diff <nome> --from <snapshot>` compara o catálogo atual com o JSON e gera Up/Down fixos no dialeto da conexão. A remoção de tabelas/colunas requer `--allow-drop`; a reversibilidade é estrutural, não recupera dados apagados. O snapshot representa apenas os recursos de schema conhecidos pelo Vereda, não substitui backup. Não executa DDL durante a geração; aplique em uma base de destino compatível, nunca reaplique uma migration inicial na base de origem já criada. A fixture do workflow gera, executa, verifica e reverte o diff SQLite em bases separadas. A fixture completa passou na [execução 49192339941](https://github.com/gabrielsouto/vereda/actions/runs/49192339941), commit `924bfb4`; comparação das opções Cake Migrations 5.2.6 ainda pendente.

### IP-39 · Inspector local de diagnóstico

O projeto gerado aceita `debug_kit.enabled` (false por padrão), `max_requests` e `max_queries`, ou `APP_DEBUG_KIT=true`. Apenas com debug ativo, `/_vereda/debug` exibe histórico navegável correlacionado pelo X-Request-ID, status, método, tempo e métricas de consultas/escritas ORM por conexão. O histórico fica em memória, limitado a 500 requisições e 200 operações detalhadas por requisição (padrão 50/50); os totais incluem operações acima do limite. SQL literal, parâmetros, erros, URL, corpo, cookies e sessão não são guardados. Acesso somente via endereço e Host loopback, sem cabeçalhos de encaminhamento e sem navegação cross-site; não habilitar atrás de proxy. Faltam os outros painéis, storage persistente e comparação com DebugKit. Testes de acesso, limite, correlação e esqueleto gerado adicionados; aceite registrado na execução [49192956721](https://github.com/gabrielsouto/vereda/actions/runs/49192956721) e no projeto gerado [49192956674](https://github.com/gabrielsouto/vereda/actions/runs/49192956674), commit `2e0e487`.

### IP-33 · Comparação com CakePHP

A fixture de coleções (incluindo zip/zipWith) passou na execução [49192533676](https://github.com/gabrielsouto/vereda/actions/runs/49192533676) sobre `c21f867`. Os demais workflows desse commit também passaram. Ainda não é aceite integral da API de Collection.

### IP-39 · Painéis de operações e inventário

O contexto de cada requisição local recebe observações sem conteúdo dos serviços de cache, mailer, renderização, sessão de servidor e Router de logs. Contadores fixos por operação registram total, falhas, ausência de resultado e tempo acumulado; não armazenam chaves, valores, SQL, mensagens de log, destinatários ou sessão. A instrumentação mantém as interfaces e motores existentes. O inspector acrescenta páginas de ambiente Go, rotas nomeadas, plugins ativos, módulos compilados (sem caminhos de replace), arquivos embarcados (nomes, sem conteúdo) e configuração permitida de sessão/locale/cache. Inventário limitado e escapado. Logs representam chamadas ao Router, não confirmação de entrega a cada destino. Métricas de sessão são apenas das operações ServerSession. Restam depreciações, variáveis de diagnóstico explicitamente autorizadas, persistência do histórico, comparação com DebugKit e outros detalhes de painel. Integração com o projeto gerado e testes dos painéis executados em [49193345793](https://github.com/gabrielsouto/vereda/actions/runs/49193345793) e [49193345736](https://github.com/gabrielsouto/vereda/actions/runs/49193345736); a falha SMTP da suíte ampliada foi corrigida separadamente.

### IP-39 · Storage opcional

`debug_kit.storage_directory` (ou `APP_DEBUG_KIT_STORAGE_DIR`) habilita um arquivo JSON versionado de histórico, com limite de 32 MiB, escrita temporária e substituição atômica. A restauração aplica os limites atuais de requisições/consultas e recusa arquivo inválido, versão desconhecida ou permissões abertas em Unix. Use uma pasta privada por processo de desenvolvimento (no Windows, configure a ACL); não compartilhe entre processos. Sem essa opção, continua em memória. Erro de gravação não altera a resposta da aplicação e é contado no painel Configuração; erro na leitura inicial impede startup para não sobrescrever histórico inválido. A gravação síncrona tem custo de I/O, portanto deve ser opt-in. Testes de restauração, limites, privacidade e falha de gravação passaram em [49193490410](https://github.com/gabrielsouto/vereda/actions/runs/49193490410), commit `9fefe1e`; projeto gerado passou em [49193490448](https://github.com/gabrielsouto/vereda/actions/runs/49193490448).

A ampliação dos painéis compilou e passou no projeto gerado ([49193345793](https://github.com/gabrielsouto/vereda/actions/runs/49193345793)); a suíte ampliada [49193345736](https://github.com/gabrielsouto/vereda/actions/runs/49193345736) passou em diagnostics, cache, logging, view e web, mas revelou uma corrida no laboratório SMTP: o cliente podia receber a resposta de AUTH antes do registro da tentativa. O laboratório agora registra a tentativa antes da resposta final, sem alterar o transporte SMTP. Acrescentada repetição de 25 execuções do teste de AUTH ao CI. Revalidação pendente.

### IP-39 · Depreciações e variáveis explícitas

`diagnostics.Deprecation(ctx, "legacy.operation")` conta ocorrências de um código estável em APIs de compatibilidade; Go não tem o sistema de avisos de depreciação em runtime do PHP. `diagnostics.Number` e `diagnostics.Flag` registram exclusivamente métricas operacionais numéricas/booleanas selecionadas pelo desenvolvedor. Não use dados pessoais, identificadores ou credenciais. Cada requisição mantém até 32 códigos e 32 variáveis; excedentes são contabilizados, nomes inválidos e números não finitos são ignorados. Não são persistidos em arquivo, mesmo com storage ativado. Testes de concorrência, limites, isolamento de snapshots e não persistência adicionados. Ainda faltam comparação direta com a referência DebugKit e variantes avançadas (por exemplo detalhes do SQL, e-mail, logs e sessão deliberadamente não coletados por padrão).

### IP-12 e IP-40 · Cliente HTTP e navegador de teste

`httpclient.Options.Jar` habilita cookies pelo contrato net/http. `JSONRequest`, `FormRequest` e `MultipartRequest` montam corpos reproduzíveis, com limite explícito de bytes no multipart. `ReadBody` e `DecodeJSON` fecham o corpo e limitam os bytes lidos, conferindo tipo de conteúdo e JSON válido. Basic Auth usa `Request.SetBasicAuth`; redirects, proxy, TLS e streaming continuam delegados ao transporte e às APIs Go. `testsuite.Browser` ganha helpers JSON/Form/Multipart e asserções de header/redirect, usando o mesmo servidor e cookie jar de teste. Testes locais acrescentados para payloads, autenticação, sessão, limite e resposta inválida. Comparação direta com Cake HTTP Client e TestSuite e variantes de proxy/certificado/streaming ainda pendentes. CI inclui os dois pacotes.

### IP-35 · Container e eventos

`container.Transient` constrói por resolução, além dos escopos Shared/PerRequest. Tags em serviços principais, `Tagged[T]` em ordem de nome, introspecção `Services()` sem instanciar, e substituição preservando tags; aliases não duplicam a lista de tags. `event.DispatchEvent` devolve o evento final com resultado explícito, dados e estado de interrupção; `Listeners` informa prioridade/ID e mantém a semântica de snapshot durante despacho. Testes de escopo, tags, tipo, substituição, ordem, resultado e remoção durante despacho incluídos no CI. Ainda faltam extensões avançadas de factories e confronto com CakePHP.

### IP-24, IP-32 e IP-34 · Regras, calendário e caminhos de dados

Catálogo tipado de validação: comprimento Unicode/bytes, intervalo inclusivo, lista tipada ou case-fold, UUID com o regex de Validation::uuid do CakePHP 5.4.5, IP, regex compilada e data com layout Go explícito. A regra não reproduz coerções PHP, PCRE completo ou parsing permissivo de datas. `calendar.AddMonthsClamped` ajusta o dia ao último do mês; `CivilDaysBetween` conta datas civis através de DST. Horários inexistentes/ambíguos seguem `time.Date`. `nested.Remove` copia apenas o caminho e compacta listas; `Flatten` preserva folhas vazias/nulas e recusa chaves ambíguas. São variantes tipadas de Hash/Chronos, não cobertura integral. Testes adicionados ao CI; comparação direta com PHP ainda pendente.

### IP-08, IP-09, IP-10 e IP-16 · Ciclo HTTP, download e entrada inválida

Componentes têm prioridade por fase (empates continuam estáveis). `ControllerResponse.Redirect` e `RedirectLocal` validam destino local e status; redirecionamentos externos são explícitos via net/http. `Download` delega ranges, HEAD e condicionais a ServeContent com nome de apresentação e Content-Disposition seguros. `AllowedHosts` é middleware opt-in de allowlist, sem confiança em X-Forwarded-Host. JSONCommand/Created exigem exatamente um valor JSON completo e respondem 413 quando o limite de corpo é excedido, antes de chamar a action. Testes de prioridades, redirects inválidos, download, ranges, host e entrada JSON inválida. Ainda faltam integração da pilha padrão, demais variantes e comparação com CakePHP.

### IP-07, IP-13, IP-14 e IP-38 · Rotas, fragments, optgroups e temas Bake

`Router.RedirectRoute` registra uma rota de redirecionamento para outra rota nomeada, preservando somente parâmetros/query selecionados, destino local e status explícito; `RouteDefaults` e `KeepQuery` auxiliam a geração. Não implementa automaticamente as rotas opcionais e todas as classes Cake. `View.RenderElement` usa o template compilado de uma página, com tema, helpers e Cells, sem layout. `Form.GroupedSelect` acrescenta optgroups, seleção, required e mensagens de erro com escape. Bake aceita `themes`/`theme` no vereda-bake.json e `--theme` nos geradores de arquivos do projeto; precedência tema > local > embutido, com fallback por arquivo. Diretórios lexicamente fora do projeto são recusados. Testes Go de ida/volta das rotas, fragments, escape e prioridade de templates; CI e comparação de todas as variantes ainda pendentes.

### IP-18 a IP-23 · Entidades, associações, lotes e behaviors

IP-18 e IP-19 passam a Em andamento por suas entregas anteriores (tipos UUID/JSON, savepoints, binds, CTEs, janelas e tuplas), com comparação PostgreSQL e regressão nos quatro bancos registradas acima. IP-20: Table.FindNamed e FinderNames registram e resolvem finders explicitamente, sem descoberta por reflexão. IP-21: HasOne e OptionalBelongsTo ganham finders e contain aninhado; OptionalBelongsTo admite BindingKey diferente de id; o lote de carregamento direto limita parâmetros a 999. IP-22: SaveMany compartilha a transação e o ciclo de SaveGraph para todo o lote, publicando callbacks pós-commit só após sucesso; DeleteManyByKey faz deleções diretas atômicas (sem hooks de entidades); AppendCollection grava filhos enviados sem excluir ausentes, com detecção de chaves duplicadas. IP-23: TouchAll aplica evento Timestamp a filtro explícito com um único instante. Testes SQLite de rollback do lote, finders, append e touch; as variantes de associação e comparação com CakePHP ainda exigem evidência específica. Nenhuma dessas frentes tem aceite integral.

### IP-43 e IP-44 · Índice de evidências e instalação versionada no CI

O [índice incremental](evidencias-instalacao.json) registra capacidade, frente, superfície upstream, arquivos, comando, commit, run e limitação. As 20 entregas funcionais indexadas têm regressão aprovada (IP-21 tem apenas regressão geral, não teste específico de todas as novas variantes). As comparações PostgreSQL distinguem confronto direto de regressão Go. `python3 scripts/auditar-paridade-instalacao.py` valida os 44 IDs, arquivos, ancestralidade dos commits e presença de evidência registrada; não consulta nem revalida a conclusão dos runs. A opção `--require-complete` falha deliberadamente até que o inventário por símbolo e seus critérios estejam cobertos; o índice ainda não substitui esse inventário.

O workflow Installation parity usa o SHA da branch, histórico Git completo, o empacotamento por proxy local já existente em `scripts/validar-modulo.py`, um consumidor com cache de módulos novo e uma instalação gerada sem replace. Monta o CakePHP fixado em dev e produção, produz o inventário e executa os comparadores de instalação disponíveis. Artefatos JSON são publicados. Execução inicial pendente; regressão dos quatro bancos, SMTP e demais workflows continua separada. Não equivale à comparação integral de todas as superfícies.

A primeira execução [49195071878](https://github.com/gabrielsouto/vereda/actions/runs/49195071878) confirmou auditoria, consumidor/gerador versionado sem replace, instalações CakePHP dev/prod e inventário. O comparador de schemas interrompeu antes de testar MySQL/SQL Server porque esperava contêineres locais com nomes fixos. O CI agora cria esses serviços descartáveis, aguarda consulta real e os remove ao final. Reexecução necessária para o aceite do fluxo completo.

### IP-06 · Opções de publicação

A CLI passa a aceitar ausência de nome (todos os plugins registrados com assets), `--overwrite` para substituir somente publicação gerenciada e `--relative` para links relativos. A publicação prepara a nova árvore antes de trocar a anterior; em erro de rename tenta restaurá-la. Repetição sem overwrite preserva publicação e retorna `unchanged`. Remoção seletiva preserva outros plugins e a origem. Diferentemente do CakePHP, o destino permanece `webroot/plugins/<nome>` e diretórios não gerenciados são protegidos, inclusive com overwrite. Testes de CLI, cópia, fallback, link relativo e substituição adicionados; comparação direta ainda pendente.

### IP-06, IP-24, IP-32, IP-33, IP-34 e IP-35 · Comparadores de aceite

`reference/cake-standard/acceptance-fixture.php` usa o CakePHP fixado para publicar JSON de casos de validação, Chronos, Hash, eventos, serviços e comandos reais de assets (cópia de todos, repetição, overwrite, symlink relativo e remoção seletiva). `go test ./testdata/acceptance` compara os mesmos casos com a API Go. A fixture de coleção anterior também passa a rodar no workflow de instalação. A comparação ignora diferenças deliberadas de localização dos assets, mas exige os mesmos conteúdos e efeitos. Execução pendente; as outras superfícies de validação, i18n, coleções, utilitários e serviços ainda não estão integralmente aceitas.

Aceite IP-06: a etapa de comparação direta da [execução 49195807785](https://github.com/gabrielsouto/vereda/actions/runs/49195807785) passou, bem como CLI/segurança no [Schema tests 49195807680](https://github.com/gabrielsouto/vereda/actions/runs/49195807680), commit `0e7b620`. A equivalência é de efeitos e conteúdo, não formato de saída textual ou destino físico. Com isso os critérios declarados de publicação, fallback, remoção e validação de caminhos de IP-06 ficam aceitos.

A [execução de instalação 49195398790](https://github.com/gabrielsouto/vereda/actions/runs/49195398790) passou integralmente no commit `14a961b` (`v0.0.0-20261214015954-14a961bc36c6`): instalação versionada, 99 arquivos de esqueleto, 1.401 arquivos de API/extensão, 63 comandos dev e 35 prod, comparadores existentes e schemas MySQL/SQL Server. IP-44 permanece aberto para a comparação de todas as superfícies e serviços do roteiro.

### IP-09 e IP-10 · Cookies criptografados e CSRF em sessão

`web.EncryptedCookie[T]` usa AES-256-GCM com nonce aleatório do Go, dados associados ao nome, validade temporal e limite de 4096 bytes; chave exclusiva de 32 bytes. Não é interoperável com o formato CakePHP. `web.SessionCSRF` armazena token no servidor por meio de `ServerSession[string]` dedicado (cookie carrega somente ID); exige token em header/form e recusa sessão revogada. Os middlewares CSRF removem multipart temporário quando foram responsáveis pelo parsing. Testes de round-trip, adulteração, troca de nome/chave, validade, revogação e limite adicionados; integração padrão e comparação com CakePHP pendentes.

### IP-21 e IP-22 · Associações e junções em lote

BelongsToMany carrega IDs distintos em lotes de até 999 parâmetros, sem N+1. Matching vazio vira condição falsa; NotMatching usa NOT EXISTS (não é invalidado por NULL na junção). Link (replace), AppendLinks e Unlink usam a transação existente ou abrem uma nova, deduplicam IDs e propagam falha sem commit parcial quando controlam a transação. A fixture SQLite verifica associações aninhadas e filtradas, HasOne, HasMany, BelongsToMany, OptionalBelongsTo por chave de ligação não padrão, ausência de relação, quatro consultas para a árvore e três para a ligação opcional aninhada, além de rollback de junção. A fixture PHP compara a árvore HasOne/HasMany/BelongsToMany. Ainda faltam demais variantes (junções compostas, dados de junction, estratégias de match e concorrência entre escritores); revalidação pendente.

### IP-12 · Contrato HTTP contra servidor local

`httpclient/contract_test.go` inicia um httptest local e executa o Cake HTTP Client fixado contra ele, comparando GET/query, POST/PUT/PATCH/DELETE/OPTIONS, formulário, Basic Auth, cookie jar, redirects, gzip, HEAD, erro 404 e upload multipart. O teste Go adicional usa proxy autenticado em loopback e lê corpo em etapas; o restante dos testes já cobre rejeição/aceite de certificado, timeout, cancelamento, retry e JSON inválido. Os contratos de TLS, proxy e streams são os de net/http, não uma cópia dos adaptadores PHP. Execução da comparação pendente.

#### Resultados e auditoria de cobertura

- IP-12: comparação direta e testes locais aprovados em [49196574622](https://github.com/gabrielsouto/vereda/actions/runs/49196574622) (etapa HTTP) e [49196574592](https://github.com/gabrielsouto/vereda/actions/runs/49196574592), revisão `7ad5579`. O equivalente de transporte usa `net/http`; não reproduz a API de adaptadores PHP. Limites, streams e cancelamento são exercitados do lado Go.
- IP-21/IP-22: fixture de associações comparada com a referência e testes Go de atomicidade aprovados nas etapas pertinentes de [49196384818](https://github.com/gabrielsouto/vereda/actions/runs/49196384818) e [49196384805](https://github.com/gabrielsouto/vereda/actions/runs/49196384805), revisão `6f8e9b3`; permanecem abertas as variantes não exercitadas.
- IP-43: `python3 scripts/auditar-paridade-instalacao.py --inventory cake-inventory.json --output evidence.json` produz lacunas exatas por arquivo, comando/perfil, opção longa extraída da ajuda e símbolo público/protegido. `covers` no índice deve listar chaves exatas, sem glob, da mesma frente. Só evidência verificada conta. `--require-complete` exige inventário, ausência de lacunas, de frentes abertas e de frentes sem registro. Ainda não há mapeamento exaustivo das chaves às evidências e o gate não valida autonomamente a veracidade de cada afirmação de equivalência nem todas as variantes de opções/configuração.

### IP-33 · Coleções aninhadas e cursores

`Nest` monta uma floresta tipada preservando a ordem de irmãos; pais ausentes viram raízes, chaves duplicadas e ciclos são recusados. `ListNested` percorre pré-ordem, pós-ordem e folhas. `TakeLast` usa memória proporcional ao limite, `StopWhen` interrompe antes do primeiro elemento correspondente, `FirstMatch` distingue ausência de valor zero, `Transpose` exige matriz retangular. A fixture CakePHP inclui esses percursos, extremos, vazios, reuso e contagem, além da comparação anterior. Teste de cursor SQLite cobre interrupção antecipada, liberação da conexão, materialização, agrupamento, agregação e erro de scan. Execução pendente; arrays associativos PHP são representados por mapas/pares ou callbacks tipados, não por coerção implícita de chaves.

### IP-05 · Hooks e ativação de plugins

`plugin load` ganha `--only-debug`, `--only-cli`, `--optional`, `--no-bootstrap`, `--no-console`, `--no-middleware`, `--no-routes`, `--no-services` e `--no-events`. O registro compilado seleciona hooks por configuração sem modificar os plugins originais; bootstrap explícito e middleware de plugins são executados na aplicação. Recarregar repõe os padrões; descarregar remove a configuração e recusa um nome não configurado. Plugin ausente opcional não impede o startup, mas dependência de plugin ativo continua obrigatória. Fixture compara códigos de saída e configuração dos comandos PHP reais com os Go, além de testar efeitos de hooks e ambiente em Go. O equivalente de instalação é `go get` + import/registro explícito; o Vereda não altera imports por descoberta dinâmica nem lê composer.lock. Comparação pendente.

A listagem simples mantém a saída anterior; `plugin list --details` apresenta JSON com plugins compilados e opcionais ausentes, ativação, configurações dos hooks, módulo Go e versão efetivamente ligada quando o registro indica `Module`. Não se lê composer.lock em Go. A restrição de argumentos a nomes compilados foi retirada para permitir a operação explícita `--optional`; nomes ausentes sem essa opção ainda são rejeitados.

IP-33: [Installation parity 49197536244](https://github.com/gabrielsouto/vereda/actions/runs/49197536244) e [Schema tests 49197536243](https://github.com/gabrielsouto/vereda/actions/runs/49197536243) passaram no commit `2ebd8ea`. Os critérios de operações do roteiro ficam aceitos; o inventário por símbolo continua separado e inclui APIs PHP de baixo nível, variantes e chaves não diretamente reproduzidas.

### IP-16 · Renderização alternativa e recuperação de erros

`ErrorHandler.Renderer` recebe status/mensagem pública/ID de requisição e formato, produz corpo e Content-Type antes do commit. Status não pode ser alterado; falha ou panic no renderer usa a resposta padrão e registra diagnóstico, inclusive durante recuperação de panic da action. Causas privadas permanecem no logger. `console.Program.OnPanic` recebe o panic e stack por sink privado, com saída genérica e código 1. Fixture CakePHP compara status 400, 401, 403, 404, 405, 409, 422, 500, 503 e ausência de detalhe 5xx em produção. Testes Go incluem HTML/JSON/XML, erros encapsulados, renderer alternativo e falha do sink. Comparação pendente; ainda resta aceite de bootstrap e comportamento debug.

O CakePHP 5.4.5 declara `events` em `PluginInterface::VALID_HOOKS`, porém o `PluginLoadCommand::buildOptionParser` não expõe `--no-events`. A fixture direta compara as opções realmente aceitas pelo Cake e o teste Go verifica `--no-events` como extensão explícita. A desativação de bootstrap também desativa os listeners do plugin, como em BasePlugin.

### IP-04 · Extração do núcleo e marcadores não literais

A contagem de marcadores não literais deixa de incluir os do próprio módulo quando `--extract-core yes`, como no CakePHP; `--marker-error` mantém detalhes por arquivo/linha (a descrição da ajuda Cake é contraditória, mas o comportamento real imprime detalhes quando habilitado). A fixture usa módulo Go descartável para comprovar seleção do núcleo com `go list -m`, sem alterar cache/repositório de dependências, e o núcleo Cake real para confirmar o efeito da opção. Compara os quatro casos core yes/no e marker-error ligado/desligado, catálogo da aplicação preservado, catálogo do núcleo separado e contagem do erro da aplicação. Mensagens internas são próprias de cada framework; não se compara literalidade do catálogo do núcleo. Execução pendente.

A etapa de CLI de plugin passou em [49198228942](https://github.com/gabrielsouto/vereda/actions/runs/49198228942), revisão `9e8bdad`. Ampliada agora para `plugin list` e `plugin loaded` reais com configuração temporária da instalação de laboratório restaurada ao final. No IP-16, HTTP 422 usa a classe base HttpException com código explícito (não existe UnprocessableEntityException na versão fixada). A referência pode divulgar uma mensagem explícita de HttpException 5xx; o Vereda deliberadamente mantém toda mensagem 5xx genérica, inclusive em debug, deixando a causa privada no logger.

O bootstrap agora recupera panic de hooks/registro antes de publicar a aplicação (`StartupPanic` retorna diagnóstico público genérico; valor e stack ficam disponíveis ao logger). O projeto gerado registra erros do bootstrap e panics de console, e testa segredo no log, não na resposta de erro, tanto em debug como em produção. Diferença intencional: o debug do Cake pode exibir detalhes internos; o Vereda restringe esses detalhes ao log/inspector local, inclusive em desenvolvimento.

Se o destino de diagnóstico do console não puder ser aberto, o fallback registra apenas a indisponibilidade, sem imprimir valor privado ou stack no stderr. O Bake inclui o novo teste de bootstrap no manifesto da aplicação gerada.

### Aceite de IP-04, IP-05 e IP-16

Na revisão `0827176`, as etapas de comparação direta de extração i18n, CLI de plugins (incluindo list/loaded) e contrato HTTP de erros passaram em [Installation parity 49198575704](https://github.com/gabrielsouto/vereda/actions/runs/49198575704). As regressões Go passaram em [Schema tests 49198575760](https://github.com/gabrielsouto/vereda/actions/runs/49198575760). Para IP-04, isso complementa os aceites de manutenção registrados acima. Para IP-05, a instalação de dependência segue os módulos Go e o registro compilado, não a descoberta dinâmica do Composer. Para IP-16, a revisão `ebd9b2f` passou nos testes de [Schema tests 49198766761](https://github.com/gabrielsouto/vereda/actions/runs/49198766761) e na etapa de instalação do consumidor e gerador sem replace de [Installation parity 49198766767](https://github.com/gabrielsouto/vereda/actions/runs/49198766767), que executa `go tool vereda check` no projeto gerado, incluindo o teste de bootstrap em debug e produção. O aceite destas linhas não implica cobertura integral do inventário por símbolo, que permanece sob IP-43.

### IP-18 e IP-25 · Tipos nativos e identidade SQLite

O DDL passa a recusar `BigInteger` com `Identity` no SQLite: somente `INTEGER PRIMARY KEY` gera rowid (inteiro assinado de 64 bits). A inspeção distingue `INT`, `BIGINT`, `INTEGER PRIMARY KEY DESC`, `WITHOUT ROWID` e chaves compostas; nulabilidade segue o catálogo, exceto o alias de rowid que nunca é nulo. MySQL ganha `JSON` nativo; SQL Server ganha `UNIQUEIDENTIFIER` e `DATETIMEOFFSET(7)`, com inspeção inversa. A matriz real verifica round-trip, diff vazio, JSON com inteiro acima de 2^53, NULL SQL e data com offset e frações. UUID no SQL Server é projetado como texto explicitamente via CONVERT, sem supor a ordem de bytes do driver. Precisão temporal configurável, suporte de tipos específicos em Bake e comparação integral com CakePHP ainda pendentes. Execução pendente.

### IP-17 e IP-19 · Quoting explícito do SELECT

`SelectQuery.QuoteIdentifiers(dialect)` cita separadamente os segmentos de identificadores, preservando a validação de nomes e parâmetros vinculados. Usa aspas duplas no SQLite/PostgreSQL, backticks no MySQL e colchetes no SQL Server. Propaga o compilador para joins, aliases, CTEs, janelas e subconsultas, inclusive para a consulta de contagem da paginação. O SQL padrão não muda. Fixture PostgreSQL compara tabela e coluna de nome reservado e maiúsculas com `enableAutoQuoting()` do Cake; SQLite exercita CTE/paginação com nomes reservados. A API `Table` e seus trechos SQL explícitos não passam a usar quoting automaticamente; essa frente permanece aberta. Execução pendente.

A distinção inversa também fica explícita no DDL SQLite: chave primária única de tipo Integer e `Identity:false` usa `INT`, com a mesma afinidade inteira, mas sem alias do rowid. A chave gerada usa `INTEGER PRIMARY KEY` e suporta IDs acima de 2^31. Schemas antigos que dependiam da geração implícita devem declarar `Identity:true`; nenhuma alteração retroativa é aplicada. A matriz SQL Server/MySQL passa a exercitar também o quoting em CTE e contagem de paginação com palavras reservadas. Execução pendente.

#### Evidências da rodada de schema/quoting

- `bfb1a4a`: [Schema tests 49199836630](https://github.com/gabrielsouto/vereda/actions/runs/49199836630), [Database matrix 49199836635](https://github.com/gabrielsouto/vereda/actions/runs/49199836635) e [Installation parity 49199836669](https://github.com/gabrielsouto/vereda/actions/runs/49199836669) aprovados; DDL/catálogo SQLite, JSON MySQL e UUID/datetimeoffset SQL Server exercitados.
- `209e1f5`: [PostgreSQL parity 49200059781](https://github.com/gabrielsouto/vereda/actions/runs/49200059781) aprovado, incluindo comparação de identificadores citados com CakePHP; [Schema tests 49200059741](https://github.com/gabrielsouto/vereda/actions/runs/49200059741) aprovado, incluindo CTE e paginação SQLite.
- `2090893`: [Database matrix 49200188570](https://github.com/gabrielsouto/vereda/actions/runs/49200188570) e [PostgreSQL parity 49200188483](https://github.com/gabrielsouto/vereda/actions/runs/49200188483) aprovados. As etapas de unitários e integração SQLite de [Schema tests 49200188474](https://github.com/gabrielsouto/vereda/actions/runs/49200188474) passaram, incluindo regressão de chave manual e rowid de 64 bits. Instalação integral desta revisão ainda em execução no momento do registro. Nenhum dos quatro itens é integralmente aceito nesta rodada.

### IP-17/IP-19/IP-20/IP-21/IP-22 · Quoting de Table e associações

`Table.QuoteIdentifiers(dialect)` preserva a estrutura original e cita identificadores gerados em busca, ordenação, paginação, chaves, CRUD, regras, lotes e bloqueio por chave. `WherePredicate` usa o mesmo compilador de expressões, sem tentar reinterpretar `Condition.SQL` (SQL explícito permanece responsabilidade da aplicação). `Contain` propaga o dialeto e o quoting para JOINs, HasMany/HasOne/OptionalBelongsTo e carregamento de BelongsToMany. Para operações independentes de associação, `BelongsToMany.QuoteIdentifiers(dialect)` habilita Matching/NotMatching e link/append/unlink. `ListQuoted` aplica o estilo à listagem de opções. Testes e comparação pendentes. Behaviors com SQL próprio e fragmentos raw não são automaticamente reescritos.

As regressões usam tabelas/colunas reservadas e maiúsculas: SQLite inclui as quatro associações, select/subquery paginada, junction link/append/unlink e matching, regras de existência, aliases, lotes e chave composta com bloqueio. PostgreSQL compara CRUD da Table com a ORM Cake real (auto quoting habilitado). MySQL e SQL Server exercitam InsertID, InsertMany, UpdateByID, OneBy, paginação e DeleteByKey. Os testes de banco são isolados. Execução pendente.

### IP-18 e IP-25 · Precisão temporal do schema

`Column.TimePrecision` representa dígitos fracionários (1..6 MySQL/PostgreSQL, 1..7 SQL Server); zero mantém o padrão anterior de cada dialeto, `schema.WholeSeconds` solicita precisão zero explicitamente. `DateTime` e `DateTimeTZ` usam DATETIME(p), TIMESTAMP(p), DATETIME2(p) e DATETIMEOFFSET(p) nos dialetos compatíveis. Inspeção lê precisão efetiva e omite o valor quando igual ao padrão, e DiffForDialect normaliza as duas declarações sem mutar snapshots. SQLite recusa precisão explícita, pois não a impõe na coluna. Regressões de DDL, tipos inválidos, equivalência de padrões, alteração/reversão e leitura do catálogo nos três bancos reais. Execução pendente; DATETIME legado SQL Server e TIMESTAMP MySQL continuam representados pelo tipo abstrato DateTime, não uma equivalência exata de todas as semânticas.

### IP-37 · Bake com tipos específicos do dialeto

`bake migration ... --dialect postgres|mysql|sqlserver|sqlite` permite declarar tipos exclusivos daquele banco, mantendo a exigência de portabilidade quando a opção é omitida. O código gerado recusa outro dialeto explicitamente. `datetime:3` e `datetimetz?:0` representam precisão fracionária três e zero (NULL permitido no segundo). Testes dos geradores cobrem validação, limites, portabilidade e guarda de dialeto. O workflow PostgreSQL gera e aplica uma migration com precisão e JSONB numa base isolada, consulta o catálogo e faz rollback. Execução pendente. A fixture Cake de quoting de Table usa `all()->toList()`; o `SelectQuery` da versão de referência não possui `toList()` diretamente.

A comparação PostgreSQL amplia o CRUD citado para HasMany com nomes reservados e campos de ligação com maiúsculas, nas estratégias select e subquery, preservando a janela da primeira página. A fixture PHP usa `targetTable` e `bindingKey` explícitos. Execução pendente.

### IP-19 · Interseção e diferença de conjuntos

`SelectQuery.Intersect` e `Except` eliminam duplicatas, `IntersectAll` e `ExceptAll` preservam/subtraem multiplicidade onde suportado (PostgreSQL e MySQL 8.0.31+). `ForDialect` seleciona capacidades sem habilitar quoting; `QuoteIdentifiers` também seleciona o dialeto. Operandos aninhados são agrupados; cadeias que passam de UNION/EXCEPT a INTERSECT preservam a ordem explícita do builder mesmo em bancos com precedência diferente. Paginação usa o mesmo dialeto na consulta de dados e contagem. Testes cobrem aridade, ordem inválida, dialeto incompatível, agrupamento, duplicatas, paginação SQLite e matriz real. A fixture PostgreSQL compara os quatro métodos do SelectQuery do CakePHP 5.4.5, incluindo multiconjuntos. Execução pendente.

A fixture PostgreSQL também passa a confrontar BIGINT perto do limite de 64 bits, data civil bissexta, timestamp com milissegundos, JSON nativo sem perda de inteiros e a distinção JSON null/NULL SQL. UUID/binário nulos e round-trip do catálogo são exercitados pelo Go, somando-se ao teste de UUID, BYTEA, DECIMAL, BOOLEAN, JSONB e timestamptz anterior. Execução pendente.

Na revisão `b9b86bb`, a comparação de conjuntos obteve os mesmos elementos e multiplicidades, mas `intersect` e `intersectAll` PHP retornaram ordem diferente apesar de `orderBy`. A comparação normaliza a ordem dos multiconjuntos PHP com sort; o teste Go exige separadamente ordenação do resultado composto. Não se mascara diferença de cardinalidade ou duplicatas.

### IP-17 · Aceite da integração PostgreSQL

O critério original da linha IP-17 (completar tipos, quoting ORM, CRUD gerado por CLI e regressão dos quatro bancos) está aceito. Revisão `d0fe135`: os cinco workflows [Installation parity 49201971651](https://github.com/gabrielsouto/vereda/actions/runs/49201971651), [PostgreSQL parity 49201971663](https://github.com/gabrielsouto/vereda/actions/runs/49201971663), [Database matrix 49201971670](https://github.com/gabrielsouto/vereda/actions/runs/49201971670), [Schema tests 49201971679](https://github.com/gabrielsouto/vereda/actions/runs/49201971679) e [Bake extensions 49201971656](https://github.com/gabrielsouto/vereda/actions/runs/49201971656) passaram. Revisão `9e3df59`: [PostgreSQL parity 49202486572](https://github.com/gabrielsouto/vereda/actions/runs/49202486572) e [Database matrix 49202486554](https://github.com/gabrielsouto/vereda/actions/runs/49202486554) passaram; [Schema tests 49202177570](https://github.com/gabrielsouto/vereda/actions/runs/49202177570) aprovou os testes de conjuntos e integração SQLite da revisão anterior. As variantes de BIGINT, data civil, timestamp com precisão, JSON/JSONB e nulos foram comparadas junto ao contrato de CRUD, quoting e associações; o projeto gerado também executou e reverteu migration específica PostgreSQL. O Go usa quoting opt-in em SQL gerado, sem reescrever fragmentos raw ou behaviors com SQL próprio. Precisão e demais contratos gerais de drivers e tipos seguem em IP-18; consultas e associações mais amplas seguem em IP-19 a IP-22, constraints e defaults em IP-25, geradores em IP-37. A auditoria exaustiva de símbolos IP-43 permanece aberta. O CI integral do último commit não estava concluído no momento deste registro.
