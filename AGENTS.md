# Instruções para agentes

Vereda é um framework web em Go inspirado no CakePHP. O CMS de exemplo
(`examples/cms`) segue o tutorial de CMS do CakePHP 5 e é comparado, caso a
caso, com uma aplicação de referência em CakePHP 5.4.5 (`reference/cakephp`).

## Princípio do projeto

Ser fiel ao CakePHP na experiência de desenvolvimento, nas convenções e nos
recursos, mas ser idiomático em Go na implementação e na arquitetura interna.
Copie do Cake o comportamento visível (nomes, rotas, comandos, opções,
mensagens, convenções); implemente com interfaces, structs, erros explícitos
e `context.Context`, nunca como tradução literal de PHP.

## Como trabalhar aqui

- Converse com Gabriel em português do Brasil. Explique as decisões em Go
  usando o que ele conhece do CakePHP, em passos pequenos e executáveis.
- O framework é o módulo da raiz (`github.com/gabrielsouto/vereda`); o CMS é outro módulo,
  que o importa por `replace`. O que é do framework fica fora de `examples/`.
- Prefira a biblioteca padrão, structs tipadas, erros explícitos e
  `context.Context` nas operações de banco.
- Cada comportamento novo vem com teste Go (SQLite em memória) e com a mesma
  funcionalidade na referência CakePHP, comparada por `scripts/comparar-artigos.py`.
- A livraria em `examples/livraria` tem referência em `reference/livraria`.
  Use `scripts/comparar-livraria.py` para conferir as rotas públicas e acrescente
  `--escrita` apenas com uma base fictícia preparada com `livraria-local.ps1 -Escrita`.
- Comente o código e escreva o README em português.
- Para continuar a paridade, consulte `docs/roteiro-vereda.md`. Retome o item
  em andamento ou o primeiro pendente cujas dependências estejam concluídas.
  Registre a evidência na linha do item ao concluir.

## Comandos

```powershell
go vet ./... ; go test ./...                           # framework
go -C examples/cms vet ./... ; go -C examples/cms test ./...
go -C examples/livraria vet ./... ; go -C examples/livraria test ./...
.\scripts\sqlserver-local.ps1                          # SQL Server 2025 no Docker (porta 11433)
.\scripts\mysql-local.ps1                              # MySQL 8.4 no Docker (porta 13306)
python scripts/comparar-artigos.py --detalhe --html      # comparação somente de leitura
go -C examples/cms run ./cmd/bake all <tabela>        # gerador estilo Bake
go run ./cmd/vereda bake project <pasta> --module <m>  # nova aplicação
```

O README descreve como subir o CMS Go e o CakePHP de referência (em
`%LOCALAPPDATA%\Vereda\cake-cms`) contra cada banco. Esta máquina usa o
Windows PowerShell 5.1: comandos passados ao `docker` não podem ter aspas
duplas internas.

A comparação que envia formulários, testa login ou faz CRUD exige
`--base-teste`. Prepare uma base fictícia com `-BancoTeste` e inicie ali os
dois servidores em portas próprias. Veja “Comparação com escrita” no README.

## Agent handoff

Before continuing an existing task:

1. Read `HANDOFF.md` when it exists.
2. Inspect `git status` and `git diff`.
3. Preserve unfinished work from previous agents.
4. Read `.handoff/conversation-tail.md` when additional historical context is required.
5. Treat repository source and tests as authoritative over historical handoff text.

Before ending substantial work:

1. Update or generate the handoff.
2. Record completed work, decisions, blockers and next steps.
3. Do not paste large diffs into the handoff; the repository is the source of truth.
