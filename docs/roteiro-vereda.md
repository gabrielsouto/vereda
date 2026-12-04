# Roteiro do Vereda · 38 entregas

Este roteiro fixa **38 entregas**, numeradas de **01** a **38**, a partir do estado do Vereda no commit `c2e1e32`. A referência de comportamento é **CakePHP 5.4.5**. O roteiro cobre as lacunas registradas nos 24 namespaces do núcleo e nos nove projetos oficiais do inventário. O CakePHP 4.4.17 permanece referência adicional quando houver um comportamento específico dessa versão. [Inventário e casos já verificados](paridade-cakephp.md) · [API do CakePHP 5.4](https://api.cakephp.org/5.4/namespace-Cake.html) · [Guia e projetos oficiais](https://book.cakephp.org/5.x/index.html)

As entregas são do framework e de suas ferramentas reutilizáveis. O CMS e a livraria servem de aplicação de referência com dados fictícios. Benchmarks e a migração do sistema de trabalho têm escopo próprio. Os itens de ORM, rotas e segurança já entregues entram como regressões quando forem ampliados.

Retome uma entrega **Em andamento** primeiro. Para começar outra, use o primeiro ID **Pendente** cujas dependências estejam concluídas. A coluna **Depende de** indica dependências dentro deste roteiro. **—** indica que a base atual já permite começar. Os IDs ficam fixos. O saldo vem da contagem das linhas pendentes ou em andamento.

Uma entrega passa a **Concluída** quando cumpre os casos de aceite, tem exemplo de uso Go e referência CakePHP equivalentes e registra os comandos e resultados de verificação. Para uma capacidade já coberta pela biblioteca padrão de Go, o exemplo e o teste demonstram o equivalente. Em persistência, confira também o estado no banco e, para casos que dependem do dialeto, valide primeiro no SQL Server e depois no MySQL. Ao fechar um item, acrescente à linha o commit e o link para a evidência na [matriz de paridade](paridade-cakephp.md).

## 01–10 · ORM, consultas e primeira extensão web

| ID | Entrega e escopo | Aceite | Depende de | Estado |
| --- | --- | --- | --- | --- |
| 01 | **Tree básico.** Criar raízes e filhos, listar a árvore em ordem e consultar caminho e descendentes. Mover um nó com seus filhos entre pais ou para a raiz. [Tree](https://book.cakephp.org/5.x/orm/behaviors/tree.html) | A mesma árvore fictícia produz a mesma ordem, caminhos e descendentes. Mover uma subárvore preserva seus filhos. Pai inexistente, ciclo e falha de gravação preservam a árvore anterior. | — | Concluída · `6fb7045` · [evidência](paridade-cakephp.md#tree-básico-no-cms) |
| 02 | **Rotas de recursos.** Declarar rotas REST, nomes e parâmetros de CRUD, selecionar ações e aninhar recursos em um escopo. [Rotas de recursos](https://book.cakephp.org/5.x/development/routing.html#resource-routing) | Um recurso com apenas listagem e detalhe resolve ambos os nomes. Um recurso aninhado passa os IDs do pai e do filho. Método incompatível e ação omitida recebem os status previstos no contrato. | — | Concluída · `330f12f` · [evidência](paridade-cakephp.md#rotas-de-recursos-no-cms) |
| 03 | **Translate.** Ler e gravar campos traduzidos, selecionar o idioma por operação, carregar traduções que a aplicação pedir e configurar fallback. [Translate](https://book.cakephp.org/5.x/orm/behaviors/translate.html) | O mesmo artigo tem campos em dois idiomas. Editar um idioma preserva o outro. No idioma ausente a consulta usa o fallback configurado. Uma falha ao gravar traduções reverte a operação. | — | Concluída · `944968e` · [evidência](paridade-cakephp.md#translate-nos-artigos) |
| 04 | **Expressões e funções SQL.** Comparações, `IN`, `LIKE`, `IS NULL`, `NOT`, parâmetros tipados e agregações `SUM`, `AVG`, `MIN` e `MAX`. [Query Builder](https://book.cakephp.org/5.x/orm/query-builder.html) | Um relatório combina grupos booleanos e agregações com nulos. Os resultados e a ordem de vinculação dos parâmetros são conferidos, inclusive para listas vazias e texto literal. | — | Concluída · `b7519d0` · [evidência](paridade-cakephp.md#expressões-sql-no-relatório-de-preços) |
| 05 | **Subconsultas, unions e paginação de consultas agrupadas.** Compor `EXISTS`, subconsultas escalares e derivadas, `UNION` e `UNION ALL`, projeções distintas e totais de paginação. | Um relatório cruza pedidos e devoluções. `UNION ALL` preserva duplicatas, `UNION` elimina duplicatas, e o total da paginação conta os grupos filtrados. As subconsultas preservam parâmetros independentes. | 04 | Concluída · `f62e5f7` · [evidência](paridade-cakephp.md#consultas-compostas-no-relatório-de-movimentos) |
| 06 | **Tipos de banco, chaves compostas e operações em lote.** Conversão de decimal, data, booleano e nulos. Busca e escrita por chave composta e operações de inserção, atualização e exclusão em lote. | Decimal e data retornam com a precisão declarada. Uma chave composta identifica a linha certa. Um lote reporta linhas afetadas e uma falha em lote transacional deixa o estado anterior. | 04 | Concluída · `2c2c692` · [evidência](paridade-cakephp.md#tipos-chaves-compostas-e-lotes-de-tarifas) |
| 07 | **Carregamento, hidratação e gravação de grafos.** Escolher projeção e estratégia de carregamento, ajustar associações com filtros, persistir associações aninhadas e aplicar os bloqueios necessários com a conexão da transação. | O mesmo pedido é lido por duas estratégias com a projeção declarada e sem duplicar a raiz. Atualizar uma coleção distingue omissão e limpeza. Falha no último vínculo reverte a raiz. Duas alterações concorrentes mantêm um grafo consistente. | 04, 06 | Concluída · `a95cd76` · [evidência](paridade-cakephp.md#leitura-e-gravação-do-grafo-de-pedido) |
| 08 | **Tree avançado.** Reordenar irmãos, manter árvores independentes, remover um nó preservando os filhos ou excluir seu ramo, verificar e reconstruir a estrutura. | Reordenar ou reconstruir uma árvore preserva as demais. A remoção com promoção mantém os filhos. O verificador detecta caminhos inválidos e a recuperação gera a ordem esperada. Escritas concorrentes preservam a estrutura. | 01, 07 | Concluída · `ca8d6a1` · [evidência](paridade-cakephp.md#tree-avançado-no-cms) |
| 09 | **Opções de Timestamp e CounterCache.** Campos e eventos configuráveis, atualização explícita com `touch` e contadores com filtros e múltiplos campos. | Um modelo usa outras colunas de data. `touch` atualiza a data escolhida. Criar, editar, transferir e excluir reconciliam os contadores filtrados. Uma falha preserva datas e contagens. | 04, 07 | Concluída · `f7e1772` · [evidência](paridade-cakephp.md#timestamp-e-countercache-nas-notas-editoriais) |
| 10 | **Eventos da aplicação e da Table.** Registro, remoção, prioridades e interrupção de listeners. Eventos de consulta, regras, gravação e confirmação de transação. [Events](https://book.cakephp.org/5.x/core-libraries/events.html) | Um listener prioritário intercepta uma operação e impede os seguintes. Um listener removido deixa de receber eventos. O evento pós-commit ocorre uma vez após sucesso, inclusive com vínculos, e permanece ausente no rollback. | 07 | Concluída · `9374622` · [evidência](paridade-cakephp.md#eventos-na-publicação-de-artigos) |

## 11–21 · Dados da aplicação, HTTP e internacionalização

| ID | Entrega e escopo | Aceite | Depende de | Estado |
| --- | --- | --- | --- | --- |
| 11 | **Localizador de Tables e serviços.** Registrar aliases, fábricas e instâncias de repositório e serviço, com substituição e escopos de vida. | Duas Tables apontam para a mesma tabela física com configurações próprias. O teste substitui um serviço sem alterar o fluxo do controller. Instâncias compartilhadas e por requisição seguem seus escopos. | — | Concluída · `80cc8e9` · [evidência](paridade-cakephp.md#localizador-de-tables-e-serviços-no-catálogo) |
| 12 | **Result sets e coleções.** Aplicar transformações, agrupar, indexar, combinar, reduzir e usar processamento preguiçoso quando aplicável. | O mesmo conjunto de artigos produz iguais agrupamentos e totais em Go e CakePHP. Uma sequência de consumo parcial lê apenas os elementos necessários, preservando ordem e tratamento de erros. | — | Concluída · `fcaf849` · [evidência](paridade-cakephp.md#coleções-de-artigos) |
| 13 | **Validação composta.** Conjuntos nomeados, regras reutilizáveis e condicionais, provedores e validação aninhada com mensagens por campo. | Criação, edição e importação selecionam conjuntos distintos. Uma regra condicional é aplicada quando seu campo dependente muda. Erros filhos indicam o caminho do campo sem perder outros erros da requisição. | — | Concluída · `6b17e6c` · [evidência](paridade-cakephp.md#validação-composta-de-artigos) |
| 14 | **Formulários sem Table.** Declarar esquema e ação, tratar campos compostos, valores de retorno e erros em estruturas aninhadas. | Um formulário de contato ou importação processa HTML e JSON com as mesmas regras. Envio inválido reapresenta valores e erros, e envio válido chama a ação uma vez. | 13 | Concluída · `fd7f779` · [evidência](paridade-cakephp.md#formulário-de-contato-sem-table) |
| 15 | **Reverse routing e restrições.** Restringir parâmetros, registrar variantes por host e extensão, gerar URL relativa ou absoluta e resolver por destino ou nome. | A URL gerada volta à ação certa, com host, base, parâmetros e query de teste. Valor ou extensão inválida não coincide com a rota. Prefixos e nomes existentes continuam resolvendo. | 02 | Concluída · `0c9c902` · [evidência](paridade-cakephp.md#urls-das-edições-por-nome-e-destino) |
| 16 | **Controllers, Components e cache condicional.** Compor componentes reutilizáveis e pontos do ciclo de vida. Atender páginas genéricas e validar `ETag` e `Last-Modified`. | Duas ações reaproveitam o mesmo componente. Os callbacks têm ordem demonstrada e podem encerrar cedo. Uma página retorna conteúdo na primeira visita e `304` com o validador correto. | 10, 11 | Concluída · `c2f221a` · [evidência](paridade-cakephp.md#componentes-e-revalidação-nas-páginas-do-jornal) |
| 17 | **Uploads, sessões no servidor e middleware HTTP.** Tratar multipart com limites, definir stores de sessão com expiração e invalidação e compor políticas de CORS e limite de requisições por escopo. | Upload válido é recebido, limite excedido é tratado e temporários são limpos. Logout invalida a sessão armazenada. Preflight permitido e proibido e resposta `429` são exercitados em escopos distintos. | 02, 11 | Concluída · `0c35972` · [evidência](paridade-cakephp.md#uploads-sessões-e-políticas-por-escopo) |
| 18 | **Segurança HTTP e tratamento de erros.** Configurar cabeçalhos, CSP e HTTPS. Centralizar erros e panics em resposta HTML ou JSON e emitir relatório para o logger da aplicação. | As políticas geram os cabeçalhos e redirecionamentos configurados. Erro de domínio e panic chegam aos renderizadores corretos com status esperado, log correlacionável e conteúdo apropriado à resposta. | 15, 16 | Concluída · `fa14b20` · [evidência](paridade-cakephp.md#csp-https-e-erros-correlacionados) |
| 19 | **Mensagens, formatação e calendário.** Catálogo e domínio de tradução, pluralização, fallback, números, moeda, datas e regras dependentes do idioma. Cobrir cálculo de calendário, recorrência e relógio de teste com os recursos adequados de Go. | Os mesmos dados são apresentados em dois idiomas, com singular, plural, moeda e data corretos. Asserções de calendário, fuso horário e recorrência usam um relógio controlado. | 03 | Concluída · `87f66a3` · [evidência](paridade-cakephp.md#resumo-editorial-em-dois-idiomas) |
| 20 | **Cliente HTTP e rede.** Configurar timeout, TLS, transporte, cabeçalhos, redirects, cancelamento e retry explícito. | Um servidor local controlado reproduz sucesso, erro, timeout, cancelamento e certificado inválido. O retry respeita os casos configurados, e o número de tentativas fica observável. | — | Concluída · `d733d8f` · [evidência](paridade-cakephp.md#cliente-http-contra-um-servidor-local) |
| 21 | **Estratégias de autenticação e escopos de autorização.** Resolver identidades por provedores e identificadores, combinar estratégias e aplicar política tanto na ação quanto na consulta. | Duas estratégias resolvem identidades no mesmo serviço. Usuário anônimo, autorizado e proibido têm respostas previstas. O escopo da consulta devolve somente registros visíveis e a ação aplica a mesma regra. | 07, 11, 17 | Concluída · `257a532` · [evidência](paridade-cakephp.md#sessão-basic-e-escopo-de-autoria) |

## 22–29 · Views, infraestrutura da aplicação e ferramentas

| ID | Entrega e escopo | Aceite | Depende de | Estado |
| --- | --- | --- | --- | --- |
| 22 | **Elements, Cells, blocos e temas.** Reutilizar partes de templates, encapsular dados e apresentação e permitir sobrescrita de blocos e temas. | A mesma Cell aparece em duas páginas, e o tema substitui um elemento sem afetar as outras páginas. Layout, blocos e escape aparecem no HTML esperado. | 16 | Concluída · `a86a830` · [evidência](paridade-cakephp.md#elements-cells-blocos-e-temas) |
| 23 | **Helpers de HTML, navegação, ativos e formatos.** Helpers para links e recursos estáticos, breadcrumbs e seleção explícita de templates e formatos JSON/XML. | Uma página resolve CSS e links sob um caminho-base, mostra breadcrumbs e devolve HTML, JSON e XML com os status e tipos de conteúdo previstos. Dados de texto chegam escapados. | 15, 22 | Concluída · `8d4b002` · [evidência](paridade-cakephp.md#navegação-ativos-e-formatos) |
| 24 | **Utilitários de dados, texto e arquivos.** Transformações de estruturas aninhadas no estilo `Hash`, convenções de inflexão, Unicode, sistema de arquivos, JSON/XML e operações de segurança cobertas pelos pacotes Go adequados. | Fixtures equivalentes exercitam busca e atualização de caminhos, transformação de árvore, pluralização, acentos, leitura em diretório temporário, conversão estruturada e primitivas de geração aleatória e comparação. | 12 | Concluída · `eed792c` · [evidência](paridade-cakephp.md#utilitários-de-dados-texto-e-arquivos) |
| 25 | **Configuração, bootstrap e plugins.** Carregar configuração por camadas, registrar módulos e serviços, disparar etapas de inicialização e configurar retry da aplicação. | Um plugin registra serviço, rota e evento em uma aplicação vazia. Configuração do ambiente substitui o padrão na ordem definida. Inicialização duplicada ou falha segue o contrato testado. | 10, 11, 15, 20 | Concluída · `4975caa` · [evidência](paridade-cakephp.md#configuração-bootstrap-e-plugins) |
| 26 | **TestSuite reutilizável.** Helpers de integração HTTP, fixtures compartilháveis, isolamento por transação e verificadores de eventos, com pontos para doubles de logs e e-mail. | Dois testes independentes usam a mesma fixture sem compartilhar mutações. Os helpers verificam status, conteúdo, sessão e evento pós-commit. A suíte cobre prazo esgotado, erro de inicialização e limpeza do isolamento. | 10, 17, 25 | Concluída · `be769fa` · [evidência](paridade-cakephp.md#suíte-de-integração-reutilizável) |
| 27 | **Console e comandos.** Registrar comandos e subcomandos, validar argumentos e opções, gerar ajuda e completion, aceitar entrada interativa e encadear execução. | O mesmo comando roda diretamente e a partir de outro, publica ajuda e candidatos, trata entrada inválida com código de saída e permite teste com IO em memória. | 25 | Concluída · `65a6598` · [evidência](paridade-cakephp.md#console-e-comandos-do-catálogo) |
| 28 | **Bake para criar e estender aplicações.** Gerar estrutura de projeto, comandos e CRUD com configuração por projeto e templates substituíveis. | Um diretório vazio gera um módulo compilável e um comando executável. Um template local altera só os arquivos escolhidos. A regeneração preserva arquivos editados conforme as opções. | 25, 27 | Concluída · `511f5b9` · [evidência](paridade-cakephp.md#bake-de-aplicações-e-comandos) |
| 29 | **Construção de esquemas e evolução de migrations.** Declarar tabelas, colunas, índices e chaves em uma API por dialeto, com reversão e inspeção do estado. | A mesma migração declara e reverte esquema equivalente em SQLite, SQL Server e MySQL. A introspecção confirma tipos, chaves e índices. Falha na reversão deixa o histórico coerente com a capacidade transacional do banco. | 06 | Concluída · `ee76ff8` · [evidência](paridade-cakephp.md#construção-de-esquemas-e-evolução-de-migrations) |

## 30–38 · Operação, integrações e verificação final

| ID | Entrega e escopo | Aceite | Depende de | Estado |
| --- | --- | --- | --- | --- |
| 30 | **Cache.** Configurações nomeadas, TTL, grupos, invalidação e backends em memória e compartilhado. Integrar o cache aos resultados de consulta. [Caching](https://book.cakephp.org/5.x/core-libraries/caching.html) | Miss, hit, expiração e invalidação por grupo são observáveis. A alteração confirmada invalida o resultado da consulta configurada. O rollback preserva o resultado já válido e dois processos consultam o mesmo backend de teste. | 10, 12, 25 | Concluída · `fe9dda7` · [evidência](paridade-cakephp.md#cache-do-catálogo-entre-processos) |
| 31 | **Locks nomeados.** Aquisição, espera com limite, expiração, liberação por proprietário e backend compartilhado. | Dois processos concorrentes tentam o mesmo lock. Só o titular realiza o trabalho protegido e pode liberar o lock. A expiração permite nova aquisição e o titular anterior é impedido de liberar a nova aquisição. | 25 | Concluída · `394265d` · [evidência](paridade-cakephp.md#locks-nomeados-entre-processos) |
| 32 | **Logging.** Níveis, destinos, canais e eventos estruturados, com contexto de requisição, erro e consulta SQL. | Um teste segue o mesmo identificador nos logs da requisição, do erro e da consulta. Níveis e canais vão aos destinos configurados e credenciais ficam protegidas. | 18, 25, 26 | Concluída · `8d493a7` · [evidência](paridade-cakephp.md#logs-correlacionados-por-requisição) |
| 33 | **Mailer.** Composição multipart, templates, anexos, cabeçalhos e transportes configuráveis, com suporte a teste de entrega. | Uma mensagem enviada ao transporte de teste tem destinatário, assunto, texto, HTML e anexo corretos. Um servidor SMTP de laboratório valida a entrega e a falha simulada volta ao chamador. | 22, 25, 26 | Concluída · `b66ecd5` · [evidência](paridade-cakephp.md#e-mail-com-templates-anexos-e-smtp-de-laboratório) |
| 34 | **Comandos de manutenção.** Inspecionar rotas, operar o cache da aplicação e de esquema, e extrair mensagens de tradução pelo console. | A CLI lista rotas nomeadas do escopo correto, invalida a configuração de cache pedida e extrai ou atualiza um catálogo de teste. Os comandos verificam o alvo e devolvem códigos de saída coerentes. | 15, 19, 27, 29, 30 | Concluída · `605bd48` · [evidência](paridade-cakephp.md#comandos-de-manutenção-rotas-cache-esquema-e-traduções) |
| 35 | **Fila de jobs.** Registrar e executar jobs, atrasar execução, tentar de novo, acompanhar estado e tratar trabalhos que falharam. | Um job agendado só fica disponível no horário previsto. O worker confirma execução bem-sucedida, respeita tentativas e atraso, e registra falhas esgotadas. Dois workers respeitam as regras de reserva do backend. | 27, 31, 32 | Concluída · `ee0c76c` · [evidência](paridade-cakephp.md#fila-de-jobs-com-tentativas-e-workers-concorrentes) |
| 36 | **Diagnóstico de desenvolvimento.** Inspecionar requisição, rotas, tempo, SQL e cache, com coleta explicável e habilitação configurada pela aplicação. | Uma requisição de referência mostra ação, tempos, consultas e cache. O teste distingue dois pedidos concorrentes e comprova que as rotas e os dados de diagnóstico ficam inacessíveis com o painel desativado. | 15, 25, 30, 32 | Concluída · `703b02c` · [evidência](paridade-cakephp.md#diagnóstico-por-requisição) |
| 37 | **Integração com Elasticsearch.** Mapear documentos, enviar alterações ao índice e pesquisar, filtrar, ordenar e paginar resultados. | A suíte usa um índice de laboratório, monta o mapeamento e cria, edita, pesquisa e remove um documento. Valida totais, paginação, falha do backend e reindexação reproduzível. | 04, 20, 25 | Concluída · `9216e07` · [evidência](paridade-cakephp.md#pesquisa-e-reindexação-no-elasticsearch) |
| 38 | **Compatibilidade do módulo e fechamento do inventário.** Verificar a instalação do framework em um módulo Go independente e auditar os casos do roteiro contra a matriz. | Um módulo de teste fora do repositório importa uma versão do Vereda, compila exemplos das APIs do roteiro e passa na suíte de compatibilidade. Os 37 IDs anteriores estão concluídos, os critérios têm evidência e os 24 componentes e nove projetos estão rastreados. | 01–37 | Concluída · `cf1e8b7` · [evidência](paridade-cakephp.md#compatibilidade-em-módulo-go-independente) |

## Rastreabilidade do inventário

A tabela liga cada componente do núcleo a pelo menos uma entrega. Os links acima e a matriz indicam quais comportamentos já foram demonstrados na base atual. [Inventário de paridade](paridade-cakephp.md)

| Núcleo CakePHP 5.4.5 | Entregas |
| --- | --- |
| `Cake\Cache` | 30, 34 |
| `Cake\Collection` | 12 |
| `Cake\Command` | 27, 28, 34 |
| `Cake\Console` | 27 |
| `Cake\Container` | 11, 25 |
| `Cake\Controller` | 16 |
| `Cake\Core` | 10, 11, 20, 25 |
| `Cake\Database` | 04, 05, 06, 07, 29 |
| `Cake\Datasource` | 07, 11, 12, 30 |
| `Cake\Error` | 18, 32 |
| `Cake\Event` | 10 |
| `Cake\Form` | 14 |
| `Cake\Http` | 16, 17, 18, 20, 23 |
| `Cake\I18n` | 03, 19 |
| `Cake\Lock` | 07, 31 |
| `Cake\Log` | 32 |
| `Cake\Mailer` | 33 |
| `Cake\Network` | 20 |
| `Cake\ORM` | 01, 03, 04, 05, 06, 07, 08, 09, 10, 11, 12 |
| `Cake\Routing` | 02, 15 |
| `Cake\TestSuite` | 26, 32, 33, 38 |
| `Cake\Utility` | 24 |
| `Cake\Validation` | 13, 14, 19 |
| `Cake\View` | 22, 23 |

| Projeto oficial | Entregas |
| --- | --- |
| Authentication | 17, 21 |
| Authorization | 21 |
| Bake | 28 |
| Chronos | 19 |
| Debug Kit | 36 |
| Elasticsearch | 37 |
| Migrations | 29, 34 |
| Phinx | 29 |
| Queue | 35 |
