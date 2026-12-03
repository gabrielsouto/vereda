"""Compara o contrato JSON das duas aplicações da livraria."""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from decimal import Decimal, ROUND_HALF_UP
import http.client
import json
import re
import subprocess
from threading import Barrier
from urllib.parse import urlencode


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


def comparar_precos(portas, livros):
    base = "/relatorios/precos-por-editora"
    for params in ({}, {"editoras": ""}, {"editoras": "1,10,20"},
                   {"editoras": "1,10", "titulo": "Livro 000001", "padrao": "Livro 00002_"},
                   {"editoras": "1,10", "titulo": "Livro 000001", "padrao": "Livro 00002_", "teto": "30"},
                   {"titulo": "O'Hara_100%"}, {"titulo": "Livro 00000_"}):
        editoras = [int(i) for i in params.get("editoras", "").split(",") if i] if "editoras" in params else range(1, 21)
        titulo, padrao = params.get("titulo"), params.get("padrao")
        regex = re.escape(padrao).replace("%", ".*").replace("_", ".") if padrao else None
        precos = {i: [] for i in editoras}
        for i in range(1, livros + 1):
            editora, nome = 1 + (i - 1) % 20, f"Livro {i:06d}"
            if editora in precos and (not (titulo or padrao) or nome == titulo or (regex and re.fullmatch(regex, nome))):
                precos[editora].append(Decimal(f"{20 + i % 100}.90"))
        esperado = []
        for editora, valores in sorted(precos.items()):
            total = sum(valores) if valores else None
            media = total / len(valores) if valores else None
            if media is not None and "teto" in params and media > Decimal(params["teto"]):
                continue
            esperado.append({"id": editora, "total": float(total) if valores else None,
                             "media": float(media.quantize(Decimal("0.01"), rounding=ROUND_HALF_UP)) if valores else None,
                             "menor": float(min(valores)) if valores else None, "maior": float(max(valores)) if valores else None})
        caminho = base + ("?" + urlencode(params) if params else "")
        for porta in portas:
            resposta = consultar(porta, caminho)
            if resposta != (200, {"editoras": esperado}):
                raise SystemExit(f"Porta {porta}, preços divergentes em {caminho}: {resposta!r}")
    erro = {"errors": {"filtros": {"formato": "Filtros de preço inválidos"}}}
    for consulta in ("editoras=1,,2", "editoras=0", "editoras%5B%5D=1", "teto=-1", "teto=abc"):
        for porta in portas:
            if consultar(porta, f"{base}?{consulta}") != (422, erro):
                raise SystemExit(f"Porta {porta}, filtro de preços inválido aceito: {consulta}")
    print("Relatório de preços igual em Go e CakePHP, com agregações, nulos, lista vazia e filtro de título literal.")


def comparar_movimentos(portas):
    base = "/relatorios/movimentos-por-cliente"
    todos = [(1, 3, 3), (2, 1, None)]
    for query, rows, total, page, limit in (
        ("", todos, 2, 1, 20),
        ("?unicos=1", [(1, 1, 3), (2, 1, None)], 2, 1, 20),
        ("?limit=1", todos[:1], 2, 1, 1),
        ("?limit=1&page=2", todos[1:], 2, 2, 1),
        ("?unidades=2&minimo=2", [(1, 2, 2)], 1, 1, 20),
        ("?unidades=3", [(1, 1, None), (2, 1, None)], 2, 1, 20),
        ("?cliente=Cliente%2002", todos[1:], 1, 1, 20),
        ("?unicos=1&minimo=2", [], 0, 1, 20),
    ):
        clientes = [{"cliente_id": i, "movimentos": n, "unidades_devolvidas": q} for i, n, q in rows]
        pages = max(1, (total + limit - 1) // limit)
        start = (page - 1) * limit + 1 if rows else 0
        paging = {"count": len(rows), "totalCount": total, "perPage": limit, "pageCount": pages,
                  "currentPage": page, "requestedPage": page, "start": start,
                  "end": start + len(rows) - 1 if rows else 0, "hasPrevPage": page > 1, "hasNextPage": page < pages}
        for porta in portas:
            resposta = consultar(porta, base + query)
            if resposta != (200, {"clientes": clientes, "paging": paging}):
                raise SystemExit(f"Porta {porta}, movimentos divergentes em {base + query}: {resposta!r}")
    not_found = {"error": "Recurso não encontrado"}
    erro = {"errors": {"filtros": {"formato": "Filtros de movimentos inválidos"}}}
    for porta in portas:
        for query in ("?limit=1&page=3", "?minimo=2&limit=1&page=2"):
            if consultar(porta, base + query) != (404, not_found):
                raise SystemExit(f"Porta {porta}, página acima do total filtrado: {query}")
        for query in ("?unicos=2", "?minimo=0", "?unidades=abc", "?cliente%5B%5D=Cliente"):
            if consultar(porta, base + query) != (422, erro):
                raise SystemExit(f"Porta {porta}, filtro de movimentos inválido aceito: {query}")
    print("Relatório de movimentos igual em Go e CakePHP, com UNION, UNION ALL, subconsultas e paginação por cliente.")


def ler_estado_banco(banco, base, query):
    if banco == "sqlserver":
        comando = ["docker", "exec", "-i", "vereda-sqlserver-1", "sh", "-c",
                   "export SQLCMDPASSWORD=$MSSQL_SA_PASSWORD; exec /opt/mssql-tools18/bin/sqlcmd -U sa -S localhost -C -b -h-1 -W -s '|' -d \"$1\"", "sh", base]
        query = "SET NOCOUNT ON;\n" + query
    else:
        comando = ["docker", "exec", "-i", "vereda-mysql-1", "sh", "-c",
                   "export MYSQL_PWD=$MYSQL_ROOT_PASSWORD; exec mysql -uroot --batch --skip-column-names \"$1\"", "sh", base]
    return subprocess.run(comando, input=query + "\n", text=True, check=True, capture_output=True).stdout.strip()


def comparar_tarifas(portas, banco, base):
    from livraria_cadastro import chamar

    def snapshot():
        return ler_estado_banco(banco, base, "SELECT editora_id, vigente_em, valor, ativa, observacao FROM tarifa_editora ORDER BY editora_id, vigente_em;")

    def tarifa(data, valor, ativa, observacao=None):
        return {"vigente_em": data, "valor": valor, "ativa": ativa, "observacao": observacao}

    origem = [tarifa("2025-01-01", "12.4500", True, "Tarifa inicial"),
              tarifa("2025-01-02", "99999999999999.1234", True), tarifa("2025-08-01", "42.5000", True)]
    outra = tarifa("2025-01-02", "10.0010", False, "")
    novas = [tarifa("2026-02-01", "0.0010", False), tarifa("2026-02-02", "21.0000", True, "Nova tarifa")]
    payload = {"editora_id": 1, "desativar_ate": "2025-06-30", "excluir_ate": "2025-01-01", "inserir": novas}
    reset = {"editora_id": 1, "desativar_ate": "2026-02-02", "excluir_ate": "2026-02-02", "inserir": origem}

    def ler(porta, editora, row):
        got = chamar(porta, f"/tarifas/{editora}/{row['vigente_em']}")
        assert got == {"editora_id": editora, **row}, (porta, editora, got)

    for porta in portas:
        for row in origem:
            ler(porta, 1, row)
        ler(porta, 2, outra)
        chamar(porta, "/tarifas/1/2025-01-02", "PUT", {"observacao": "Outra origem"}, 403,
               {"Origin": "https://outra-origem.example"})
    anterior = snapshot()
    assert len(anterior.splitlines()) == 4, "Use uma base de teste recém-preparada"
    for escritor, leitor in (portas, portas[::-1]):
        alterada = {**origem[1], "observacao": "Chave composta"}
        chamar(escritor, "/tarifas/1/2025-01-02", "PUT", {"observacao": alterada["observacao"]})
        try:
            ler(leitor, 1, alterada)
            ler(leitor, 2, outra)
        finally:
            chamar(escritor, "/tarifas/1/2025-01-02", "PUT", {"observacao": None})
        assert snapshot() == anterior
        invalido = {**payload, "inserir": [{**novas[0], "valor": "0.00001"}]}
        chamar(escritor, "/tarifas/lote", "POST", invalido, 422)
        duplicado = {**payload, "inserir": [novas[0], origem[1]]}
        chamar(escritor, "/tarifas/lote", "POST", duplicado, 500)
        assert snapshot() == anterior, "A falha de chave composta não reverteu o lote"
        try:
            assert chamar(escritor, "/tarifas/lote", "POST", payload) == {"atualizadas": 2, "excluidas": 1, "inseridas": 2}
            chamar(leitor, "/tarifas/1/2025-01-01", status=404)
            ler(leitor, 1, {**origem[1], "ativa": False})
            ler(leitor, 1, origem[2])
            ler(leitor, 2, outra)
            for row in novas:
                ler(leitor, 1, row)
        finally:
            chamar(escritor, "/tarifas/lote", "POST", reset)
        assert snapshot() == anterior, "A limpeza não restaurou as tarifas originais"
    print("Tarifas conferidas com decimal exato, data, booleano, NULL, chave composta, contagem e rollback físico do lote.")


def comparar_grafos(portas, banco, base):
    from livraria_cadastro import chamar

    def item(livro, quantidade, notas):
        return {"livro_id": livro, "quantidade": quantidade,
                "notas": [{"funcionario_id": autor, "texto": texto} for autor, texto in notas]}

    fixture = {"id": 1, "funcionario_id": 2, "itens": [
        item(1, 2, [(2, "Separar para retirada"), (3, "Conferir a embalagem")]),
        item(3, 1, [(2, "Embalar em separado")])]}
    for porta in portas:
        for strategy in ("select", "subquery"):
            rota = f"/pedidos/1/grafo?estrategia={strategy}"
            assert chamar(porta, rota) == fixture
            assert chamar(porta, rota + "&minimo=2&notas_de=3") == {
                **fixture, "itens": [item(1, 2, [(3, "Conferir a embalagem")])]}
            assert chamar(porta, rota + "&minimo=99") == {**fixture, "itens": []}
            assert chamar(porta, f"/pedidos/2/grafo?estrategia={strategy}") == {"id": 2, "funcionario_id": 3, "itens": []}

    go, cake = portas
    pedido = chamar(go, "/api/pedidos", "POST", {"data": "2026-02-01T12:00:00", "cliente_id": 1, "funcionario_id": 2}, 201)
    id_pedido = pedido["id"]
    assert isinstance(id_pedido, int) and 0 < id_pedido <= 2147483647
    rota = f"/pedidos/{id_pedido}/grafo"

    def snapshot():
        return ler_estado_banco(banco, base, f"""
            SELECT id, funcionario_id FROM pedido WHERE id = {id_pedido};
            SELECT id, livro_id, quantidade FROM item_pedido WHERE pedido_id = {id_pedido} ORDER BY id;
            SELECT n.id, n.item_id, n.funcionario_id, n.texto FROM nota_item n
            JOIN item_pedido i ON n.item_id = i.id WHERE i.pedido_id = {id_pedido} ORDER BY n.id;
        """)

    def editar(porta, campos, status=200):
        return chamar(porta, rota, "PUT", campos, status)

    def conferir(campos):
        for porta in portas:
            assert chamar(porta, rota + "?estrategia=subquery") == {"id": id_pedido, **campos}

    inicial = {"funcionario_id": 2, "itens": [item(1, 2, [(2, "Original")]), item(3, 1, [(3, "Manter")])]}
    try:
        for escritor, leitor in (portas, portas[::-1]):
            assert editar(escritor, inicial) == {"id": id_pedido, **inicial}
            conferir(inicial)
            assert editar(escritor, {"funcionario_id": 3})["itens"] == inicial["itens"]
            assert editar(escritor, {"itens": [{"livro_id": 1, "quantidade": 4}, item(3, 1, [])]})["itens"] == [
                item(1, 4, [(2, "Original")]), item(3, 1, [])]
            anterior = snapshot()
            ruim = {"funcionario_id": 1, "itens": [item(1, 9, [(2, "Reverter")]), item(3, 7, [(2147483647, "Autor ausente")])]}
            editar(escritor, ruim, 500)
            assert snapshot() == anterior, "Mudanças no pedido ou nos vínculos sobreviveram ao rollback"
            assert editar(escritor, {"itens": []}) == {"id": id_pedido, "funcionario_id": 3, "itens": []}
            assert chamar(leitor, rota)["itens"] == []

        a = {"funcionario_id": 2, "itens": [item(1, 14, [(2, "Go")])]}
        b = {"funcionario_id": 3, "itens": [item(3, 15, [(3, "Cake")])]}
        inicio = Barrier(2, timeout=10)

        def concorrente(porta, proposta):
            inicio.wait()
            return editar(porta, proposta)

        with ThreadPoolExecutor(max_workers=2) as pool:
            writes = [pool.submit(concorrente, go, a), pool.submit(concorrente, cake, b)]
            assert [write.result() for write in writes] == [{"id": id_pedido, **a}, {"id": id_pedido, **b}]
        final = chamar(go, rota)
        assert final in [{"id": id_pedido, **a}, {"id": id_pedido, **b}]
        assert chamar(cake, rota) == final
    finally:
        editar(go, {"itens": []})
        chamar(go, f"/api/pedidos/{id_pedido}", "DELETE", status=204)
    print("Grafos conferidos com duas estratégias, projeção filtrada, omissão, limpeza, rollback físico e escritas concorrentes.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--go", type=int, default=8090)
    parser.add_argument("--cake", type=int, default=8790)
    parser.add_argument("--livros", type=int, default=20000)
    parser.add_argument("--relatorios", action="store_true", help="Compara o relatório de livros por editora")
    parser.add_argument("--precos", action="store_true", help="Compara as estatísticas de preço por editora")
    parser.add_argument("--movimentos", action="store_true", help="Compara pedidos e devoluções agrupados por cliente")
    parser.add_argument("--escrita", action="store_true", help="Executa o CRUD cruzado em uma base fictícia de teste")
    parser.add_argument("--tarifas", action="store_true", help="Compara chaves compostas e lotes de tarifas na base descartável")
    parser.add_argument("--grafos", action="store_true", help="Compara leitura e gravação de grafos na base descartável")
    parser.add_argument("--base-teste", help="Nome da base descartável usada pelos dois servidores")
    parser.add_argument("--banco", choices=["sqlserver", "mysql"], default="sqlserver")
    args = parser.parse_args()
    if args.livros < 8:
        parser.error("a comparação da segunda página exige ao menos oito livros")
    if (args.tarifas or args.grafos) and (not args.escrita or not re.fullmatch(r"livraria_teste_[0-9a-f]{12}", args.base_teste or "")):
        parser.error("--tarifas e --grafos exigem --escrita e --base-teste livraria_teste_<12 hex>")
    comparar((args.go, args.cake), args.livros)
    if args.relatorios:
        comparar_relatorio((args.go, args.cake), args.livros)
    if args.precos:
        comparar_precos((args.go, args.cake), args.livros)
    if args.movimentos:
        comparar_movimentos((args.go, args.cake))
    if args.tarifas:
        comparar_tarifas((args.go, args.cake), args.banco, args.base_teste)
    if args.grafos:
        comparar_grafos((args.go, args.cake), args.banco, args.base_teste)
    if args.escrita:
        from livraria_cadastro import conferir_cadastro

        conferir_cadastro((args.go, args.cake))
