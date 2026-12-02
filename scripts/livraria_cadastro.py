"""Percorre cadastros isolados e valida as relações de ida e volta."""

from concurrent.futures import ThreadPoolExecutor
import http.client
import json
from uuid import uuid4


def chamar(porta, path, metodo="GET", corpo=None, status=200, headers=None):
    conn = http.client.HTTPConnection("127.0.0.1", porta, timeout=15)
    try:
        opts = {"Accept": "application/json", **(headers or {})}
        if corpo is not None:
            opts["Content-Type"] = "application/json"
            corpo = json.dumps(corpo).encode()
        conn.request(metodo, path, body=corpo, headers=opts)
        resposta = conn.getresponse()
        raw = resposta.read()
        if resposta.status != status:
            raise RuntimeError(f"Porta {porta}, {metodo} {path}: HTTP {resposta.status}, esperava {status}\n{raw[:1000]!r}")
        if status == 204:
            assert not raw, f"HTTP 204 com corpo em {path}"
            return None
        assert resposta.headers.get_content_type() == "application/json", (path, resposta.headers)
        dados = json.loads(raw)
        if status == 201:
            assert resposta.headers["Location"] == f"{path}/{dados['id']}"
        return dados
    finally:
        conn.close()


def conferir_cadastro(portas):
    metadata = [chamar(porta, "/api/catalogo") for porta in portas]
    assert metadata[0] == metadata[1], "Catálogos divergentes"
    assert metadata[0]["escrita"], "Inicie as duas aplicações com a escrita habilitada em uma base fictícia"
    assert len(metadata[0]["recursos"]) == 9
    assert all(
        chamar(porta, "/api/autores", "POST", {"nome": "Gravação de outra origem"}, 403,
               {"Origin": "https://outra-origem.example"}) == {"error": "Acesso negado"}
        for porta in portas
    )
    for escritor, leitor in (portas, portas[::-1]):
        validar_fluxo(escritor, leitor)
    print("Cadastros conferidos nas duas direções. 9 tabelas, 20 caminhos de relação, conflitos e rollback.")


def validar_fluxo(escritor, leitor):
    marca = uuid4().hex[:8]
    isbn = "99" + f"{int(marca, 16):011d}"
    criados = {}
    total_pedidos = chamar(escritor, "/api/pedidos")["paging"]["totalCount"]

    def criar(recurso, dados, **editados):
        path = f"/api/{recurso}"
        row = chamar(escritor, path, "POST", dados, 201)
        id = row["id"]
        criados[(recurso, id)] = [dados, False]
        assert chamar(leitor, f"{path}/{id}") == row
        if editados:
            row = alterar(recurso, id, **editados)
        return id, row

    def alterar(recurso, id, **editados):
        entrada, _ = criados[(recurso, id)]
        novo = {**entrada, **editados}
        path = f"/api/{recurso}/{id}"
        row = chamar(leitor, path, "PUT", novo)
        criados[(recurso, id)][0] = novo
        assert chamar(escritor, path) == row
        assert all(row.get(chave) == val for chave, val in editados.items() if chave != "itens")
        return row

    def apagar(recurso, id, porta=leitor):
        path = f"/api/{recurso}/{id}"
        chamar(porta, path, "DELETE", status=204)
        criados[(recurso, id)][1] = True
        assert chamar(escritor if porta == leitor else leitor, path, status=404) == {"error": "Recurso não encontrado"}

    def relacao(de, id, nome, ids):
        path = f"/api/{de}/{id}/relacoes/{nome}"
        a, b = (chamar(porta, path) for porta in (escritor, leitor))
        assert a == b, (path, a, b)
        obtido = a
        if isinstance(ids, list):
            obtido = [r["id"] for r in a["registros"]]
            assert a["paging"]["totalCount"] == len(ids), (path, a)
        elif a is not None:
            obtido = a["id"]
        assert obtido == ids, (path, obtido, ids)

    def ausente(recurso, dados, chave, mensagem="A referência não existe"):
        erro = chamar(escritor, f"/api/{recurso}", "POST", dados, 422)
        assert erro == {"errors": {chave: {"invalido": mensagem}}}, (recurso, erro)

    def conflito(recurso, dados=None, id=None):
        base = f"/api/{recurso}"
        erro = chamar(escritor, base if id is None else f"{base}/{id}",
                       "POST" if id is None else "DELETE", dados, 409)
        assert erro == {"error": "Conflito com os registros existentes"}, erro

    try:
        editora, _ = criar("editoras", {"nome": f"Editora {marca}", "cnpj": "00000000000000",
                           "website": "https://editora.example.org", "endereco": "Rua fictícia"},
                           endereco="Avenida fictícia")
        autor, _ = criar("autores", {"nome": f"Autor {marca}"}, nome=f"Autor revisto {marca}")
        outro, _ = criar("autores", {"nome": f"Coautor {marca}"})
        dados = {"titulo": f"Livro {marca}", "preco": "9999999999999999.99", "isbn": isbn,
                 "edicao": 1, "ano_publicacao": "2025", "editora_id": editora, "autor_ids": [autor]}
        livro, row = criar("livros", dados, edicao=2)
        assert row["preco"] == dados["preco"]
        conflito("livros", id=livro)
        link = chamar(leitor, f"/api/livros/{livro}/relacoes/vinculos")["registros"][0]["id"]
        vinculo, _ = criar("autorias", {"autor_id": outro, "livro_id": livro}, livro_id=livro)
        cliente, _ = criar("clientes", {"nome": f"Cliente {marca}", "cpf": "00000000000",
                          "telefone": "0000000000"}, telefone="0000000001")
        gerente, _ = criar("funcionarios", {"nome": f"Gerente {marca}", "cpf": "00000000000", "gerente_id": None})
        funcionario, _ = criar("funcionarios", {"nome": f"Funcionário {marca}", "cpf": "00000000000", "gerente_id": gerente},
                               nome=f"Funcionário revisto {marca}")
        carteira = {"numero": "00000000000", "categoria": "B", "funcionario_id": funcionario}
        habilitacao, _ = criar("habilitacoes", carteira, categoria="AB")
        venda = {"data": "2026-01-12T05:06:07", "cliente_id": cliente, "funcionario_id": funcionario,
                 "itens": [{"livro_id": livro, "quantidade": 2}]}
        pedido, row = criar("pedidos", venda, data="2026-01-13T05:06:07")
        item = row["itens"][0]["id"]
        avulso, _ = criar("itens", {"pedido_id": pedido, "livro_id": 1, "quantidade": 2}, quantidade=3)
        for origem, id, nome, destinos in [
            ("editoras", editora, "livros", [livro]), ("livros", livro, "editora", editora),
            ("autores", autor, "livros", [livro]), ("livros", livro, "autores", sorted([autor, outro])),
            ("autores", autor, "vinculos", [link]), ("livros", livro, "vinculos", sorted([link, vinculo])),
            ("autorias", vinculo, "autor", outro), ("autorias", vinculo, "livro", livro),
            ("clientes", cliente, "pedidos", [pedido]), ("pedidos", pedido, "cliente", cliente),
            ("funcionarios", funcionario, "pedidos", [pedido]), ("pedidos", pedido, "funcionario", funcionario),
            ("funcionarios", funcionario, "gerente", gerente), ("funcionarios", gerente, "subordinados", [funcionario]),
            ("funcionarios", funcionario, "habilitacao", habilitacao), ("habilitacoes", habilitacao, "funcionario", funcionario),
            ("pedidos", pedido, "itens", sorted([item, avulso])), ("itens", item, "pedido", pedido),
            ("livros", livro, "itens", [item]), ("itens", item, "livro", livro),
        ]:
            relacao(origem, id, nome, destinos)
        for opcional in ("gerente", "habilitacao"):
            relacao("funcionarios", gerente, opcional, None)

        for recurso, id in [("editoras", editora), ("autores", autor), ("livros", livro), ("clientes", cliente),
                            ("funcionarios", funcionario), ("funcionarios", gerente), ("pedidos", pedido)]:
            conflito(recurso, id=id)
        for recurso, duplicado in [
            ("livros", dados), ("habilitacoes", carteira), ("autorias", {"autor_id": autor, "livro_id": livro}),
            ("itens", {"pedido_id": pedido, "livro_id": livro, "quantidade": 1}),
        ]:
            conflito(recurso, dados=duplicado)

        inexistente = 2147483647
        for recurso, esperado, corpo in [
            ("livros", "editora_id", dados),
            ("funcionarios", "gerente_id", criados[("funcionarios", funcionario)][0]),
            ("habilitacoes", "funcionario_id", carteira),
            ("autorias", "autor_id", {"autor_id": autor, "livro_id": livro}),
            ("autorias", "livro_id", {"autor_id": autor, "livro_id": livro}),
            ("pedidos", "cliente_id", venda), ("pedidos", "funcionario_id", venda),
            ("itens", "pedido_id", {"pedido_id": pedido, "livro_id": livro, "quantidade": 1}),
            ("itens", "livro_id", {"pedido_id": pedido, "livro_id": livro, "quantidade": 1}),
        ]:
            ausente(recurso, {**corpo, esperado: inexistente}, esperado)
        ausente("itens", {"pedido_id": pedido, "livro_id": 2, "quantidade": 0}, "quantidade", "Informe um inteiro positivo")
        path = f"/api/pedidos/{pedido}"
        anterior = chamar(escritor, path)
        invalido = {**venda, "itens": [{"livro_id": livro, "quantidade": 9}, {"livro_id": inexistente, "quantidade": 1}]}
        ausente("pedidos", invalido, "itens")
        assert chamar(leitor, "/api/pedidos")["paging"]["totalCount"] == total_pedidos + 1
        chamar(escritor, path, "PUT", invalido, 422)
        assert chamar(leitor, path) == anterior
        livre = f"/api/livros/{livro}"
        anterior = chamar(leitor, livre)
        chamar(escritor, livre, "PUT", {**dados, "autor_ids": [outro, inexistente]}, 422)
        assert chamar(leitor, livre) == anterior

        apagar("itens", avulso)
        row = alterar("pedidos", pedido, itens=[{"livro_id": livro, "quantidade": 5}])
        assert [(r["id"], r["quantidade"]) for r in row["itens"]] == [(item, 5)]
        # Duas substituições concorrentes devem deixar uma coleção inteira.
        colecoes = [[{"livro_id": livro, "quantidade": 7}], [{"livro_id": 1, "quantidade": 8}]]
        with ThreadPoolExecutor(max_workers=2) as pool:
            tasks = [pool.submit(chamar, porta, path, "PUT", {**venda, "itens": colecao})
                     for porta, colecao in zip((escritor, leitor), colecoes)]
            for task in tasks:
                task.result()
        final = chamar(escritor, path)["itens"]
        assert [{k: item[k] for k in ("livro_id", "quantidade")} for item in final] in colecoes
        alterar("pedidos", pedido, itens=[])
        apagar("pedidos", pedido)
        apagar("habilitacoes", habilitacao)
        relacao("funcionarios", funcionario, "habilitacao", None)
        alterar("funcionarios", funcionario, gerente_id=None)
        relacao("funcionarios", gerente, "subordinados", [])
        apagar("funcionarios", gerente)
        apagar("funcionarios", funcionario)
        apagar("clientes", cliente)
        apagar("autorias", vinculo)
        with ThreadPoolExecutor(max_workers=2) as pool:
            tasks = [pool.submit(chamar, porta, livre, "PUT", {**dados, "autor_ids": [id]})
                     for porta, id in zip((escritor, leitor), (autor, outro))]
            for task in tasks:
                task.result()
        assert chamar(leitor, livre)["autor_ids"] in ([autor], [outro])
        alterar("livros", livro, autor_ids=[])
        apagar("livros", livro)
        apagar("autores", autor)
        apagar("autores", outro)
        apagar("editoras", editora)
    finally:
        # A limpeza usa exclusivamente as chaves que a rodada criou.
        for (recurso, id), (entrada, removido) in reversed(criados.items()):
            if removido:
                continue
            try:
                path = f"/api/{recurso}/{id}"
                if recurso in ("pedidos", "livros"):
                    chave = "itens" if recurso == "pedidos" else "autor_ids"
                    chamar(escritor, path, "PUT", {**entrada, chave: []})
                chamar(escritor, path, "DELETE", status=204)
            except RuntimeError as exc:
                print(f"Falha na limpeza do registro criado {recurso}/{id}: {exc}")
    print(f"Porta {escritor} gravou, porta {leitor} leu e editou. Relações e exclusões verificadas.")
