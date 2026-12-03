"""Compara o contrato JSON das duas aplicações da livraria."""

import argparse
from collections import Counter
import http.client
import json


def consultar(porta, caminho):
    conn = http.client.HTTPConnection("127.0.0.1", porta, timeout=15)
    try:
        conn.request("GET", caminho, headers={"Accept": "application/json", "Connection": "close"})
        resposta = conn.getresponse()
        corpo = resposta.read()
        if resposta.headers.get_content_type() != "application/json":
            raise ValueError(f"Porta {porta}, {caminho}: HTTP {resposta.status}, corpo {corpo[:200]!r}")
        return resposta.status, json.loads(corpo)
    finally:
        conn.close()


def comparar(portas, n):
    casos = {
        "/livros?limit=4": (4, n, 1),
        "/livros?page=2&limit=4": (min(n - 4, 4), n, 5),
        "/livros?editora_id=1": (min((n - 1) // 20 + 1, 20), (n - 1) // 20 + 1, 1),
        "/livros?editora_id=99": (0, 0, None),
        "/livros?sort=titulo&direction=desc&limit=4": (4, n, 1),
        f"/livros?page={n + 1}": None,
    }
    for caminho, esperado in casos.items():
        go, cake = (consultar(porta, caminho) for porta in portas)
        if json.dumps(go, sort_keys=True) != json.dumps(cake, sort_keys=True):
            raise SystemExit(f"Divergência em {caminho}:\nGo: {go!r}\nCakePHP: {cake!r}")
        status, corpo = go
        if esperado is None:
            if go != (404, {"error": "Recurso não encontrado"}):
                raise SystemExit(f"404 inesperado em {caminho}: {go!r}")
        else:
            qtd, total, primeiro = esperado
            livros = corpo["livros"]
            if status != 200 or len(livros) != qtd or corpo["paging"]["totalCount"] != total:
                raise SystemExit(f"Página inesperada em {caminho}: {corpo!r}")
            if livros and livros[0]["id"] != primeiro:
                raise SystemExit(f"Primeiro livro inesperado em {caminho}: {livros[0]!r}")
            for livro in livros:
                ids = [autor["id"] for autor in livro["autores"]]
                if len(ids) != livro["id"] % 4 or ids != sorted(ids) or livro["editora"]["id"] != livro["editora_id"]:
                    raise SystemExit(f"Associações inesperadas em {caminho}: {livro!r}")
        print(f"{caminho}: Go e CakePHP devolveram HTTP {status} e o mesmo JSON.")

    gerente = {"id": 1, "nome": "Gerente 01"}
    funcionarios = [
        {**gerente, "gerente_id": None, "gerente": None, "habilitacao": None},
        {"id": 2, "nome": "Funcionario 02", "gerente_id": 1, "gerente": gerente,
         "habilitacao": {"id": 1, "numero": "00000000001", "categoria": "B"}},
        {"id": 3, "nome": "Funcionario 03", "gerente_id": 1, "gerente": gerente, "habilitacao": None},
    ]
    pedido = {"id": 1, "cliente_id": 1, "funcionario_id": 2,
              "cliente": {"id": 1, "nome": "Cliente 01"}, "funcionario": {"id": 2, "nome": "Funcionario 02"},
              "itens": [
                  {"id": i, "livro_id": livro, "quantidade": qtd,
                   "livro": {"id": livro, "titulo": f"Livro {livro:06d}"}}
                  for i, livro, qtd in [(1, 1, 2), (2, 3, 1)]
              ]}
    pedido_vazio = {"id": 2, "cliente_id": 2, "funcionario_id": 3,
                    "cliente": {"id": 2, "nome": "Cliente 02"}, "funcionario": {"id": 3, "nome": "Funcionario 03"},
                    "itens": []}
    for caminho, status, esperado in [
        ("/funcionarios", 200, funcionarios), ("/pedidos/1", 200, pedido), ("/pedidos/2", 200, pedido_vazio),
        ("/pedidos/999", 404, {"error": "Recurso não encontrado"}),
    ]:
        for porta in portas:
            resposta = consultar(porta, caminho)
            if json.dumps(resposta, sort_keys=True) != json.dumps((status, esperado), sort_keys=True):
                raise SystemExit(f"Porta {porta}, {caminho}: resposta divergente {resposta!r}")
        print(f"{caminho}: Go e CakePHP devolveram HTTP {status} e o mesmo JSON.")


def comparar_relatorio(portas, livros):
    base = "/relatorios/livros-por-editora"
    for ano in (None, 2002, 2025, 1900):
        caminho = base if ano is None else f"{base}?ano={ano}"
        contagem = Counter(1 + (i - 1) % 20 for i in range(1, livros + 1) if ano is None or 2000 + i % 26 == ano)
        editoras = [{"id": i, "nome": f"Editora {i:02d}", "total_livros": contagem[i]} for i in range(1, 21)]
        for porta in portas:
            status, corpo = consultar(porta, caminho)
            if status != 200 or corpo != {"editoras": editoras}:
                raise SystemExit(f"Porta {porta}, relatório divergente em {caminho}: {status}, {corpo!r}")
    erro = {"errors": {"ano": {"formato": "Informe um ano de quatro dígitos"}}}
    for consulta in ("ano=", "ano=0000", "ano=202x", "ano%5B%5D=2020"):
        for porta in portas:
            if consultar(porta, f"{base}?{consulta}") != (422, erro):
                raise SystemExit(f"Porta {porta}, ano inválido aceito: {consulta}")
    print("Relatório por editora igual em Go e CakePHP, com filtro, totais zero e erros de ano.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--go", type=int, default=8090)
    parser.add_argument("--cake", type=int, default=8790)
    parser.add_argument("--livros", type=int, default=20000)
    parser.add_argument("--relatorios", action="store_true", help="Compara o relatório de livros por editora")
    parser.add_argument("--escrita", action="store_true", help="Executa o CRUD cruzado em uma base fictícia de teste")
    args = parser.parse_args()
    if args.livros < 8:
        parser.error("a comparação da segunda página exige ao menos oito livros")
    comparar((args.go, args.cake), args.livros)
    if args.relatorios:
        comparar_relatorio((args.go, args.cake), args.livros)
    if args.escrita:
        from livraria_cadastro import conferir_cadastro

        conferir_cadastro((args.go, args.cake))
