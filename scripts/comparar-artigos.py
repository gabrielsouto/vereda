"""Compara as respostas HTTP locais do Go e do CakePHP com a fixture esperada."""

import argparse
from base64 import b64encode
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from html import unescape
from html.parser import HTMLParser
from http.cookiejar import CookieJar
from hashlib import sha256
import json
import os
from pathlib import Path
import re
import subprocess
from threading import Barrier
from time import sleep
from uuid import uuid4
from urllib.error import HTTPError
from urllib.parse import parse_qsl, quote, urlencode, urlparse
from urllib.request import HTTPCookieProcessor, HTTPRedirectHandler, Request, build_opener, urlopen
from xml.etree import ElementTree


LIA, RUI = "lia@example.org", "rui@example.org"
SENHA = "vereda-lab"  # senha de laboratório das migrações 004
SESSOES = {}


def sessao(porta, email=LIA):
    """Um navegador já logado, reaproveitado entre as chamadas à API."""
    if (porta, email) not in SESSOES:
        SESSOES[(porta, email)] = Navegador(porta, email)
    return SESSOES[(porta, email)]


def chamar(porta, caminho="/articles", status=200, corpo=None):
    """Faz a requisição e devolve (JSON, cabeçalhos). POST quando há corpo, com o
    login de lia@example.org: a criação exige usuário logado e o autor é ele."""
    dados = None if corpo is None else corpo.encode("utf-8")
    pedido = Request(f"http://127.0.0.1:{porta}{caminho}", data=dados, method="GET" if dados is None else "POST")
    pedido.add_header("Accept", "application/json")
    abrir = urlopen
    if dados is not None:
        pedido.add_header("Content-Type", "application/json")
        abrir = sessao(porta).abrir
    try:
        resposta = abrir(pedido, timeout=15)
    except HTTPError as erro:
        resposta = erro
    with resposta:
        tipo = resposta.headers.get_content_type()
        if resposta.status != status or tipo != "application/json":
            raise SystemExit(f"Resposta HTTP inesperada em {porta} {caminho}: {resposta.status} {tipo}, esperava {status}")
        return json.load(resposta), resposta.headers


def consultar(porta, caminho="/articles", status=200):
    return chamar(porta, caminho, status)[0]


def comparar_catalogo(portas, artigos):
    def titulos(rows):
        return [{"id": row["id"], "title": row["title"].strip()} for row in rows]

    expected = {"articles": titulos(artigos), "lia_articles": titulos(row for row in artigos if row["user_id"] == 7)}
    for name, port in portas:
        for _ in range(2):
            actual = consultar(port, "/article-catalog")
            if actual != expected:
                raise SystemExit(f"{name}: catálogo divergente {actual!r}, esperado {expected!r}")
    print("Go e CakePHP: aliases de artigos devolveram catálogos independentes em requisições sucessivas.")


def comparar_colecoes(portas, artigos):
    for path, limit in [("/article-collections", 100), ("/article-collections?take=1", 1), ("/article-collections?take=0", 0)]:
        groups, index, authors = {}, {}, {}
        rows = artigos[:limit]
        for row in rows:
            author = row["user"]["email"]
            item = {"id": row["id"], "title": row["title"], "author": author}
            groups.setdefault(author, []).append(item)
            index[str(item["id"])] = item
            authors[str(item["id"])] = author
        expected = {
            "by_author": groups, "by_id": index, "author_by_id": authors,
            "totals": {"count": len(rows), "title_chars": sum(len(row["title"]) for row in rows)},
        }
        for name, port in portas:
            actual = consultar(port, path)
            if actual != expected:
                raise SystemExit(f"{name}: coleções divergentes em {path}: {actual!r}, esperado {expected!r}")
    invalid = {"errors": {"take": {"range": "Informe um inteiro entre 0 e 100"}}}
    for name, port in portas:
        for limit in ("", "-1", "101", "1.5"):
            actual = consultar(port, f"/article-collections?take={limit}", status=422)
            if actual != invalid:
                raise SystemExit(f"{name}: erro de limite divergente para {limit!r}: {actual!r}")
    print("Go e CakePHP: projeção, grupos, índices, combinações e totais iguais, incluindo consumo parcial e vazio.")


def comparar_validacao_composta(portas):
    prefix = "/article-validation"
    edit = f"{prefix}/edit/primeira-pauta"
    required = {"_required": "Campo obrigatório"}
    source_code = {"sourceCode": "Use letras maiúsculas, hífen e números"}
    revision = "Informe o motivo da mudança de título"
    create_ok = {"scenario": "create", "valid": True}
    edit_ok = {"scenario": "edit", "valid": True}
    import_ok = {"scenario": "import", "valid": True}
    cases = [
        (f"{prefix}/create", {}, 422, {"errors": {"title": required}}),
        (f"{prefix}/create", {"title": 1234567890}, 422, {"errors": {"title": {"scalar": "Informe um texto"}}}),
        (f"{prefix}/create", {"title": "Nova pauta semanal"}, 200, create_ok),
        (edit, {}, 200, edit_ok),
        (edit, {"title": "Primeira pauta"}, 200, edit_ok),
        (edit, {"title": "Mudança de pauta"}, 422, {"errors": {"revision_note": {"_required": revision}}}),
        (edit, {"title": "Mudança de pauta", "revision_note": ""}, 422, {"errors": {"revision_note": {"_empty": revision}}}),
        (edit, {"title": "Mudança de pauta", "revision_note": "Revisão semanal"}, 200, edit_ok),
        (f"{prefix}/import", {"source": "CMS-1", "entries": [{"title": "Nova pauta semanal", "source_id": "CMS-2"}]}, 200, import_ok),
        (f"{prefix}/import", {}, 422, {"errors": {"source": required, "entries": required}}),
        (f"{prefix}/import", {"source": "CMS-1", "entries": []}, 422, {"errors": {"entries": {"_empty": "Informe pelo menos um artigo"}}}),
        (f"{prefix}/import", {"source": "CMS-1", "entries": {}}, 422, {"errors": {"entries": {"list": "Informe uma lista de artigos"}}}),
        (f"{prefix}/import", {
            "source": "arquivo",
            "entries": [
                {"title": "Curto"},
                {"title": "Nova pauta semanal", "source_id": "local"},
                None, [], {}, False,
            ],
        }, 422, {"errors": {
            "source": source_code,
            "entries.0.title": {"minLength": "O título precisa de pelo menos 10 caracteres"},
            "entries.0.source_id": required,
            "entries.1.source_id": source_code,
            "entries.2": {"_empty": "Informe um artigo"},
            "entries.3": {"object": "Informe um objeto"},
            "entries.4.title": required,
            "entries.4.source_id": required,
            "entries.5": {"object": "Informe um objeto"},
        }}),
    ]
    for name, port in portas:
        baseline = consultar(port, "/articles/primeira-pauta")
        articles = consultar(port, "/articles")
        for path, body, status, expected in cases:
            actual, _ = chamar(port, path, status, json.dumps(body, ensure_ascii=False))
            if actual != expected:
                raise SystemExit(f"{name}: validação divergente em {path} com {body!r}: {actual!r}, esperava {expected!r}")
        if consultar(port, "/articles/primeira-pauta") != baseline or consultar(port, "/articles") != articles:
            raise SystemExit(f"{name}: a validação alterou os artigos")
    print("Go e CakePHP: conjuntos de criação, edição e importação, regra condicional e erros por caminho conferidos.")


class ContactPage(HTMLParser):
    def __init__(self, html):
        super().__init__()
        self.fields, self.errors, self.receipt = {}, {}, {}
        self.capture = None
        self.feed(html)

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "input" and attrs.get("name") in ("sender[name]", "sender[email]"):
            self.fields[attrs["name"]] = attrs.get("value", "")
        elif tag == "textarea" and attrs.get("name") == "message":
            self.capture = (tag, self.fields, "message", [])
        elif tag == "dd" and attrs.get("id", "").startswith("receipt-"):
            self.capture = (tag, self.receipt, attrs["id"], [])
        elif tag == "div" and attrs.get("class") == "error-message":
            key = attrs.get("id", "").replace(".", "-")
            self.capture = (tag, self.errors, key, [])

    def handle_data(self, data):
        if self.capture:
            self.capture[3].append(data)

    def handle_endtag(self, tag):
        if self.capture and self.capture[0] == tag:
            _, target, key, text = self.capture
            target[key] = "".join(text)
            self.capture = None


def comparar_contato(portas):
    path = "/contact"
    sender = {"name": 'Lia <Arquivo> & revisão', "email": "lia@example.org"}
    message = "Olá, revisão semanal!"
    receipt = {"sender": sender, "message_chars": len(message)}
    invalid = {
        "sender.email": {"email": "Informe um e-mail válido"},
        "message": {"minLength": "A mensagem precisa de pelo menos 10 caracteres"},
    }
    for name, port in portas:
        browser = Navegador(port)
        get = ContactPage(browser.tela_formulario(path))
        if get.fields != {"sender[name]": "", "sender[email]": "", "message": ""} or get.errors or get.receipt:
            raise SystemExit(f"{name}: tela inicial de contato inesperada {vars(get)!r}")
        fields = {"sender[name]": sender["name"], "sender[email]": "email inválido", "message": "Curta"}
        status, _, body = browser.enviar(fields, caminho=path)
        page = ContactPage(body)
        html_errors = {key.replace(".", "-") + "-error": next(iter(messages.values())) for key, messages in invalid.items()}
        if status != 422 or page.fields != fields or page.errors != html_errors or page.receipt:
            raise SystemExit(f"{name}: contato inválido em HTML: HTTP {status} {vars(page)!r}")
        status, _, body = browser.enviar({"sender": "Lia", "message[]": "Texto"}, caminho=path)
        page = ContactPage(body)
        if status != 422 or page.errors != {"sender-error": "Informe um objeto", "message-error": "Informe um texto"} or page.receipt:
            raise SystemExit(f"{name}: tipos inválidos no contato HTML: HTTP {status} {vars(page)!r}")
        fields.update({"sender[email]": sender["email"], "message": message})
        status, _, body = browser.enviar(fields, caminho=path)
        page = ContactPage(body)
        want = {"receipt-name": sender["name"], "receipt-email": sender["email"], "receipt-message-chars": str(receipt["message_chars"])}
        if status != 200 or page.receipt != want or page.errors:
            raise SystemExit(f"{name}: recibo HTML: HTTP {status} {vars(page)!r}")

        for payload, code, expected in [
            ({"sender": sender, "message": message}, 200, receipt),
            ({"sender": {**sender, "email": "email inválido"}, "message": "Curta"}, 422, {"errors": invalid}),
            ({"sender": {}, "message": message}, 422, {"errors": {
                "sender.name": {"_required": "Campo obrigatório"}, "sender.email": {"_required": "Campo obrigatório"},
            }}),
            ({"sender": [], "message": message}, 422, {"errors": {"sender": {"object": "Informe um objeto"}}}),
        ]:
            request = Request(
                f"http://127.0.0.1:{port}{path}", data=json.dumps(payload, ensure_ascii=False).encode("utf-8"),
                headers={"Content-Type": "application/json", "Accept": "application/json"},
            )
            try:
                response = urlopen(request, timeout=15)
            except HTTPError as error:
                response = error
            with response:
                if response.status != code or response.headers.get_content_type() != "application/json":
                    raise SystemExit(f"{name}: formulário JSON retornou HTTP {response.status} {response.read()[:500]!r}")
                actual = json.load(response)
                if actual != expected:
                    raise SystemExit(f"{name}: contato JSON divergente com {payload!r}: {actual!r}, esperava {expected!r}")
    print("Go e CakePHP: contato em HTML e JSON devolveu os mesmos erros, valores reapresentados e recibo.")


def comparar_reverse_routing(portas):
    revista, arquivo = "revista.example.org", "arquivo.example.org"
    target = "/portal/edicoes/10"
    query = "q=pauta+recente"
    expected = {
        "by_name": f"https://{revista}{target}.json?{query}",
        "by_destination": f"https://{revista}{target}.json?{query}",
        "archive": f"https://{arquivo}{target}.json?{query}",
        "text": f"https://{revista}{target}.txt?{query}",
        "relative": f"/portal/previas/10.json?{query}",
    }

    def local(port, generated):
        parsed = urlparse(generated)
        path = parsed.path + (f"?{parsed.query}" if parsed.query else "")
        headers = {"Accept": "application/json"}
        if parsed.netloc:
            headers["Host"] = parsed.netloc
        # Executa na porta de laboratório, preservando o host virtual e o caminho gerados.
        request = Request(f"http://127.0.0.1:{port}{path}", headers=headers)
        try:
            response = urlopen(request, timeout=15)
        except HTTPError as error:
            response = error
        with response:
            return response.status, response.headers.get_content_type(), response.read().decode("utf-8")

    for name, port in portas:
        links = consultar(port, "/edition-links")
        if links != expected:
            raise SystemExit(f"{name}: URLs geradas {links!r}, esperava {expected!r}")
        for key, edition in [("by_name", "revista"), ("by_destination", "revista"), ("archive", "arquivo"), ("relative", "previa")]:
            status, media, body = local(port, links[key])
            record = {"id": 10, "title": "Primeira pauta", "edition": edition, "q": "pauta recente"}
            if status != 200 or media != "application/json" or json.loads(body) != record:
                raise SystemExit(f"{name}: URL {key} não voltou à ação esperada: HTTP {status} {body[:500]}")
        status, media, body = local(port, links["text"])
        if (status, media, body) != (200, "text/plain", "10 | Primeira pauta | pauta recente\n"):
            raise SystemExit(f"{name}: variante TXT inesperada: HTTP {status} {media} {body[:500]}")
        for broken in [
            f"https://{revista}/portal/edicoes/zero.json", f"https://{revista}/portal/edicoes/010.json",
            f"https://{revista}{target}.xml", f"https://{revista}{target}", f"https://{arquivo}{target}.txt",
            f"https://{revista}/edicoes/10.json", f"https://outro.example.org{target}.json",
        ]:
            status, _, _ = local(port, broken)
            if status != 404:
                raise SystemExit(f"{name}: URL inválida {broken} retornou HTTP {status}")
    print("Go e CakePHP: URLs por nome e destino voltam às ações, com base, hosts, extensões, ID e query conferidos.")


def comparar_sala(portas, artigos):
    destaque = next((article["title"] for article in artigos if article["id"] == 10), "Sem artigo em destaque")
    for nome, porta in portas:
        for slug, titulo, variante, rotulo, bloco, heading in (
            ("caderno", "Caderno", "caderno", "Pauta do caderno", "Artigo para revisão",
             "Notas &lt;em&gt;em revisão&lt;/em&gt;"),
            ("inicio", "Início", "base", "Em destaque", "Seleção da redação", "Leitura &amp; pesquisa"),
        ):
            with urlopen(f"http://127.0.0.1:{porta}/reading-room/{slug}", timeout=15) as response:
                if response.status != 200 or response.headers.get_content_type() != "text/html":
                    raise SystemExit(f"{nome}: resposta inesperada para a sala de leitura")
                body = response.read().decode("utf-8")
            fragments = (
                f"<title>{titulo} · Sala de leitura</title>",
                'id="reading-room"',
                f"<h1>{heading}</h1>",
                'id="reading-sidebar"',
                f"<h2>{bloco}</h2>",
                'id="featured-article"',
                f'<span class="featured-label" data-variant="{variante}">{rotulo}</span>',
            )
            titles = re.findall(r'<p class="article-title">([^<]*)</p>', body)
            if any(body.count(fragment) != 1 for fragment in fragments) or [unescape(text) for text in titles] != [destaque]:
                raise SystemExit(f"{nome}: layout, bloco, Cell, tema ou escape divergente em {slug}: {body}")
    print("Go e CakePHP: Cell reutilizada, elemento temático isolado, blocos e escape conferidos.")


def comparar_formatos(portas, artigos):
    root = "/portal/catalogo"
    article = next((item for item in artigos if item["id"] == 10), None)
    label = '<em title="teste">A & B</em>'
    query = "?" + urlencode({"label": label})
    for nome, porta in portas:
        def fetch(path, status, tipo, accept="*/*"):
            req = Request(f"http://127.0.0.1:{porta}{path}", headers={"Accept": accept})
            try:
                result = urlopen(req, timeout=15)
            except HTTPError as error:
                result = error
            with result:
                if result.status != status or result.headers.get_content_type() != tipo:
                    raise SystemExit(f"{nome}: {path} retornou {result.status} {result.headers.get_content_type()}")
                return result.read().decode("utf-8")

        home = fetch(root, 200, "text/html")
        if f'href="{root}/10"' not in home:
            raise SystemExit(f"{nome}: link do catálogo perdeu a base")
        if article:
            html = fetch(root + "/10" + query, 200, "text/html", "application/json")
            tokens = Tokens()
            tokens.feed(html)
            links = [dict(token[2]) for token in tokens.saida if token[:2] == ("abre", "a")]
            crumbs = [token for token in tokens.saida if token[:2] == ("abre", "nav")
                      and dict(token[2]).get("aria-label") == "Localização"]
            styles = [dict(token[2]).get("href") for token in tokens.saida
                      if token[:2] == ("abre", "link") and dict(token[2]).get("rel") == "stylesheet"]
            if (len(crumbs) != 1 or ("texto", "Catálogo & pesquisa") not in tokens.saida
                    or not any(link.get("href", "").startswith(root + "?")
                               and dict(parse_qsl(urlparse(link["href"]).query)) == {"origem": "leitura & pesquisa"}
                               for link in links)
                    or ("texto", label) not in tokens.saida
                    or not any(token[0] == "abre" and dict(token[2]).get("aria-current") == "page" for token in tokens.saida)
                    or len(styles) != 1 or styles[0] != "/portal/assets/catalog.css"):
                raise SystemExit(f"{nome}: navegação, CSS ou escape divergente: {html}")
            css = fetch(styles[0], 200, "text/css")
            if "font-style: italic" not in css:
                raise SystemExit(f"{nome}: CSS inesperado")
            expected = {"id": 10, "title": article["title"], "label": label}
            if json.loads(fetch(root + "/10.json" + query, 200, "application/json", "text/html")) != expected:
                raise SystemExit(f"{nome}: JSON do catálogo divergente")
            xml = ElementTree.fromstring(fetch(root + "/10.xml" + query, 200, "application/xml", "text/html"))
            if xml.tag != "article" or {child.tag: child.text or "" for child in xml} != {
                **expected, "id": "10",
            } or any(len(child) for child in xml):
                raise SystemExit(f"{nome}: XML do catálogo divergente")

        missing = root + "/99999999"
        fetch(missing, 404, "text/html")
        if json.loads(fetch(missing + ".json", 404, "application/json")) != {"error": "Recurso não encontrado"}:
            raise SystemExit(f"{nome}: JSON de artigo ausente divergente")
        xml = ElementTree.fromstring(fetch(missing + ".xml", 404, "application/xml"))
        if xml.tag != "error" or xml.findtext("message") != "Recurso não encontrado":
            raise SystemExit(f"{nome}: XML de artigo ausente divergente")
    print("Go e CakePHP: links, CSS, breadcrumbs, escape e status dos três formatos conferidos.")


def comparar_utilitarios(portas, artigos):
    item = next((artigo for artigo in artigos if artigo["id"] == 10), None)
    if item is None:
        return
    artigo = {"id": item["id"], "title": item["title"]}
    expected = {
        "original": artigo["title"],
        "updated": ["Ação & Café", "Revisão de café"],
        "tree": [
            {"id": 1, "value": "Redação", "children": [
                {"id": 2, "value": "Crônicas", "children": [{"id": 3, "value": "Café", "children": []}]},
            ]},
            {"id": 4, "value": "Arquivo", "children": []},
        ],
        "names": {"plural": "blog_categories", "singular": "person", "invariant": "news", "camel": "AçãoEditorial"},
        "unicode": {"nfc": "Ação & Café", "slug": "Acao-Cafe"},
        "file": "catalog.json",
        "json": artigo,
        "xml": artigo,
        "security": {"bytes": 32, "equal": True, "changed": False},
    }
    for nome, porta in portas:
        actual = consultar(porta, "/utility-catalog")
        if actual != expected:
            raise SystemExit(f"{nome}: utilitários divergentes: {actual!r}; esperado {expected!r}")
    print("Go e CakePHP: caminhos aninhados, árvore, inflexão, Unicode, arquivo, JSON, XML e comparação conferidos.")


def comparar_plugin_catalogo(portas, artigos, label):
    expected = {
        "label": label,
        "attempts": 2,
        "phases": ["bootstrap", "routes", "ready"],
        "articles": [item["title"] for item in artigos],
    }
    for nome, porta in portas:
        for _ in range(2):
            actual = consultar(porta, "/plugin-catalog")
            if actual != expected:
                raise SystemExit(f"{nome}: plugin divergente: {actual!r}; esperado {expected!r}")
    print("Go e CakePHP: configuração, serviço, rota, eventos de inicialização e retry do plugin conferidos.")


def comparar_elasticsearch(go_binary, cake_root, php, php_args, endpoint, artigos):
    parsed = urlparse(endpoint)
    if parsed.scheme != "http" or parsed.hostname != "127.0.0.1" or parsed.path not in ("", "/"):
        raise SystemExit("Use a origem HTTP 127.0.0.1 do Elasticsearch de laboratório.")
    endpoint = endpoint.rstrip("/")
    suffix = uuid4().hex[:12]
    commands = (
        ("go", [str(Path(go_binary).resolve())], None),
        ("cake", [php, *php_args, "bin/cake.php"], Path(cake_root).resolve()),
    )
    fixture = [{key: row[key] for key in ("id", "title", "user_id")} for row in artigos]
    cleanup = []

    def rest(path, method="GET"):
        try:
            with urlopen(Request(endpoint + path, method=method), timeout=15) as response:
                return json.load(response)
        except HTTPError as exc:
            if exc.code != 404 or method != "DELETE":
                raise

    if rest("/")["version"]["number"] != "9.2.3":
        raise SystemExit("O ensaio reproduzível usa Elasticsearch 9.2.3.")
    try:
        for label, command, cwd in commands:
            alias = f"vereda-lab-{label}-{suffix}"
            indices = [alias + "-v1", alias + "-v2"]
            cleanup.extend(indices)
            env = dict(os.environ, CMS_ELASTICSEARCH_URL=endpoint, CMS_ELASTICSEARCH_ALIAS=alias)

            def run(*args, status=0, configuration=env):
                result = subprocess.run(
                    [*command, "search", "catalog", *args], cwd=cwd, env=configuration,
                    capture_output=True, timeout=40, text=True, encoding="utf-8",
                )
                if result.returncode != status or (status and not result.stderr.strip()):
                    raise SystemExit(f"{label} {args}: código {result.returncode}, saída {result.stdout} {result.stderr}")
                return result.stdout

            def expect(items, total=None, *options):
                got = json.loads(run("find", *options))
                assert got == {"total": len(items) if total is None else total, "documents": items}, (label, options, got)

            run("rebuild", "--index", indices[0])
            mapping = rest(f"/{indices[0]}/_mapping")[indices[0]]["mappings"]
            assert mapping["dynamic"] == "strict" and mapping["properties"] == {
                "id": {"type": "long"}, "title": {"type": "text"}, "user_id": {"type": "long"},
            }, mapping
            expect(fixture)
            lia = [row for row in fixture if row["user_id"] == 7]
            expect(lia[::-1][:1], len(lia), "--user", "7", "--sort", "desc", "--limit", "1")
            expect(lia[::-1][1:2], len(lia), "--user", "7", "--sort", "desc", "--limit", "1", "--page", "2")
            expect([], len(lia), "--user", "7", "--limit", "1", "--page", "3")
            new = {"id": 9000, "title": "Marfim editorial", "user_id": 7}
            run("put", "--id", "9000", "--title", new["title"], "--user", "7")
            expect([new], 1, "--query", "marfim", "--user", "7")
            new.update(title="Rubi editorial", user_id=9)
            run("put", "--id", "9000", "--title", new["title"], "--user", "9")
            expect([], 0, "--query", "marfim")
            expect([new], 1, "--query", "rubi", "--user", "9")
            run("delete", "--id", "9000")
            expect([], 0, "--query", "rubi")
            run("put", "--id", "9000", "--title", new["title"], "--user", "9")
            run("rebuild", "--index", indices[0], status=1)
            expect([new], 1, "--query", "rubi")
            run("rebuild", "--index", indices[1])
            expect(fixture)
            assert set(rest(f"/_alias/{alias}")) == {indices[1]}
            run("find", status=1, configuration=dict(env, CMS_ELASTICSEARCH_URL="http://127.0.0.1:1"))
    finally:
        for index in cleanup:
            rest("/" + index, "DELETE")
    print("Go e CakePHP: mapeamento, CRUD, busca, janela, falha e troca de índice conferidos no Elasticsearch 9.2.3.")


def comparar_console(go_binary, cake_root, php, php_args, artigos):
    cake_root = Path(cake_root).resolve()
    commands = {
        "Go": ([str(Path(go_binary).resolve())], None),
        "CakePHP": ([php, *php_args, "bin/cake.php"], cake_root),
    }
    for name, (command, cwd) in commands.items():
        def run(*args, stdin="", exit_code=0):
            result = subprocess.run(
                [*command, *args], cwd=cwd, input=stdin, capture_output=True,
                text=True, encoding="utf-8", timeout=30,
            )
            if result.returncode != exit_code:
                raise SystemExit(f"{name} {args!r}: saída {result.returncode}, esperava {exit_code}\n"
                                 f"{result.stdout}\n{result.stderr}")
            return re.sub(r"\x1b\[[0-9;]*m", "", result.stdout), result.stderr

        for author in ("all", "lia", "rui"):
            expected = [{"id": row["id"], "title": row["title"]} for row in artigos
                        if author == "all" or row["user"]["email"] == f"{author}@example.org"]
            direct, _ = run("catalog", "list", author, "--format", "json")
            chained, _ = run("catalog", "preview", author, "--format", "json")
            if json.loads(direct) != expected or json.loads(chained) != expected:
                raise SystemExit(f"{name}: catálogo ou encadeamento divergente para {author}")
            plain, _ = run("catalog", "list", author)
            if plain.splitlines() != [f"{row['id']}\t{row['title']}" for row in expected]:
                raise SystemExit(f"{name}: catálogo texto divergente para {author}")
        interactive, _ = run("catalog", "preview", "--format", "json", stdin="rui\n")
        if "Autor" not in interactive or json.loads(interactive[interactive.index("["):]) != json.loads(direct):
            raise SystemExit(f"{name}: execução interativa divergente {interactive!r}")
        help_text, _ = run("catalog", "list", "--help")
        if not all(fragment in help_text for fragment in ("author", "--format", "Lista artigos do catálogo.")):
            raise SystemExit(f"{name}: ajuda incompleta {help_text!r}")
        subcommands, _ = run("completion", "subcommands", "catalog")
        options, _ = run("completion", "options", "catalog", "list")
        if name == "Go":
            values, _ = run("completion", "catalog", "list", "--format", "j")
            if values.split() != ["json"]:
                raise SystemExit("Go: completion do valor da opção divergente")
        if set(subcommands.split()) != {"list", "preview"} or "--format" not in options.split():
            raise SystemExit(f"{name}: completion divergente {subcommands!r} / {options!r}")
        for invalid in (["catalog", "list"], ["catalog", "list", "outro"],
                        ["catalog", "list", "all", "--format", "xml"]):
            _, stderr = run(*invalid, exit_code=1)
            if not stderr.strip():
                raise SystemExit(f"{name}: comando inválido sem diagnóstico {invalid!r}")
        run("catalog", "preview", stdin="", exit_code=1)
    print("Go e CakePHP: console direto, encadeado, interativo, ajuda, completion e erros conferidos.")


def comparar_console_padrao(vereda, cake_root, php, php_args, projeto=None):
    """Compara identificação da versão e requisições da sondagem CLI local."""
    from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
    from threading import Thread

    class Fixture(BaseHTTPRequestHandler):
        requests = 0

        def do_GET(self):
            Fixture.requests += 1
            self.send_response(200)
            self.send_header("Content-Length", "5")
            self.end_headers()
            self.wfile.write(b"pauta")

        def log_message(self, *_):
            pass

    configs = (
        ("Go", [str(Path(vereda).resolve())], projeto, "Go:", "Requisições concluídas:"),
        ("CakePHP", [php, *php_args, "bin/cake.php"], Path(cake_root).resolve(), "PHP:", "Total Requests made:"),
    )
    with ThreadingHTTPServer(("127.0.0.1", 0), Fixture) as server:
        worker = Thread(target=server.serve_forever)
        worker.start()
        try:
            endpoint = f"http://127.0.0.1:{server.server_port}/pauta"
            env = {**os.environ, "DEBUG": "true", "APP_DEBUG": "true", "DATABASE_URL": "sqlite://localhost/:memory:"}
            for nome, cmd, cwd, runtime, counter in configs:
                def executar(*args, ambiente=env, sucesso=True):
                    return subprocess.run([*cmd, *args], cwd=cwd, env=ambiente, text=True, encoding="utf-8",
                                          check=sucesso, capture_output=True, timeout=30)
                if executar("version", "-q").stdout.strip():
                    raise SystemExit(f"{nome} version -q produziu saída")
                opcoes = {"version": "", "benchmark": "--n --t"}
                if projeto:
                    opcoes["server"] = "--document_root -d --frankenphp -f --host -H --ini_path -I --port -p"
                    opcoes["counter_cache"] = "--assoc -a --limit -l --page -p"
                    comandos = executar("completion", "commands").stdout.split()
                    if not {"server", "benchmark", "version", "counter_cache"} <= set(comandos):
                        raise SystemExit(f"{nome} comandos ausentes: {comandos}")
                    if "model" not in executar("completion", "subcommands", "bake").stdout.split():
                        raise SystemExit(f"{nome} não completa bake model")
                    for group, child, required in (
                        ("schema_cache", "build", ["--connection", "-c"]),
                        ("schema_cache", "clear", ["--connection", "-c"]),
                        ("cache", "clear_all", []),
                        ("i18n", "init", ["--plugin", "-p"]),
                        ("i18n", "extract", ["--app", "--exclude", "--exclude-plugins", "--extract-core",
                                             "--files", "--marker-error", "--merge", "--no-location",
                                             "--output", "--overwrite", "--paths", "--plugin", "-p"]),
                    ):
                        flags = executar("completion", "options", group, child).stdout.split()
                        if not set(required + ["-q", "--quiet", "-v", "--verbose", "-h", "--help"]) <= set(flags):
                            raise SystemExit(f"{nome} opções de {group} {child} incompletas: {flags}")
                    home = executar("routes", "generate", "controller:Pages", "action:display", "home").stdout.strip()
                    if home != "> /":
                        raise SystemExit(f"{nome} URL de Pages.display(home) inesperada: {home!r}")
                    prod = {**env, "DEBUG": "false", "APP_DEBUG": "false"}
                    if "benchmark" in executar("completion", "commands", ambiente=prod).stdout.split() or not executar(
                            "benchmark", "--help", ambiente=prod, sucesso=False).returncode:
                        raise SystemExit(f"{nome} benchmark disponível em produção")
                for nome_cmd, proprias in opcoes.items():
                    flags = executar("completion", "options", nome_cmd).stdout.split()
                    if sorted(flags) != sorted(("--help -h --quiet -q --verbose -v " + proprias).split()):
                        raise SystemExit(f"{nome} opções inesperadas de {nome_cmd}: {flags}")
                    ajuda = executar(nome_cmd, "-h").stdout
                    if any(flag not in ajuda for flag in flags):
                        raise SystemExit(f"{nome} ajuda incompleta de {nome_cmd}: {ajuda}")
                erros = [["version", "--ausente"], ["benchmark"], ["completion"]]
                if projeto:
                    erros.extend([["counter_cache"], ["server", "--ausente"]])
                for argv in erros:
                    falha = executar(*argv, sucesso=False)
                    if falha.returncode != 1 or not falha.stderr.strip():
                        raise SystemExit(f"{nome} {argv}: esperava erro no stderr e código 1, obtive {falha}")
                version = executar("version", "-v").stdout.splitlines()
                if not version or not version[0] or not any(line.startswith(runtime) for line in version):
                    raise SystemExit(f"{nome} version -v não mostrou a versão e o runtime: {version!r}")
                before = Fixture.requests
                output = executar("benchmark", endpoint, "--n", "3", "--t", "5").stdout
                if Fixture.requests - before != 3 or f"{counter} 3" not in output.splitlines():
                    raise SystemExit(f"{nome} benchmark não executou e reportou três GETs: {output!r}")
                if executar("benchmark", endpoint, "--n", "2", "-q").stdout.strip() or Fixture.requests - before != 5:
                    raise SystemExit(f"{nome} benchmark -q deveria realizar dois GETs sem relatório")
                invalido = executar("benchmark", endpoint, "--n", "1", sucesso=False)
                if invalido.returncode != 1 or Fixture.requests - before != 5:
                    raise SystemExit(f"{nome} aceitou uma amostra insuficiente")
        finally:
            server.shutdown()
            worker.join()
    print("Go e CakePHP: ajuda, completion, version e benchmark com três GETs e dois em modo silencioso conferidos.")


def comparar_views_padrao(projeto, cake_root, php, php_args):
    """Compara templates reais do Bake e do Cake em uma aplicação gerada."""
    import tempfile

    fixtures = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"
    project = Path(projeto).resolve()
    result = subprocess.run([php, *php_args, str(fixtures / "views-fixture.php")], cwd=Path(cake_root).resolve(),
                            check=True, capture_output=True, encoding="utf-8", timeout=30)
    with tempfile.TemporaryDirectory(prefix="vereda-views-padrao-") as temp:
        report = Path(temp) / "views.json"
        report.write_text(result.stdout, encoding="utf-8")
        overlay = Path(temp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(project / "views_compare_test.go"):
                                                   str(fixtures / "views_compare_test.go.txt")}}), encoding="utf-8")
        subprocess.run(["go", "test", "-overlay", str(overlay), "-run", "^TestComparacaoDeViewsComCakePHP$", "-count=1", "-v", "."],
                       cwd=project, env={**os.environ, "VEREDA_CAKE_VIEWS_FIXTURE": str(report)}, check=True, timeout=120)
    print("Go e CakePHP: Ajax, cinco elementos Flash, e-mail HTML/texto e erros HTML 400/500 conferidos.")


def comparar_diretorio_publico(projeto, cake_root, php, php_args):
    """Compara o document root selecionado em tempo de execução e o encerramento."""
    import signal
    import socket
    import tempfile
    from time import monotonic
    from urllib.error import URLError

    windows = os.name == "nt"
    process_group = {"creationflags": subprocess.CREATE_NEW_PROCESS_GROUP} if windows else {"start_new_session": True}
    with tempfile.TemporaryDirectory(prefix="vereda-document-root-") as directory:
        root = Path(directory)
        binary = root / ("server.exe" if windows else "server")
        subprocess.run(["go", "build", "-o", str(binary), "."], cwd=projeto, check=True, timeout=90)
        ini = root / "php.ini"
        ini.write_text("precision=9\n", encoding="ascii")
        configs = (
            ("Go", [str(binary)], projeto, []),
            ("CakePHP", [php, *php_args, "bin/cake.php"], cake_root, []),
            ("Go -I", [str(binary)], projeto, ["-I", str(ini)]),
            ("CakePHP -I", [php, *php_args, "bin/cake.php"], cake_root, ["-I", str(ini)]),
        )
        public = root / "public"
        public.mkdir()
        (public / "fixture.txt").write_bytes(b"Vereda e CakePHP")
        # O runner PHP delega ao index.php do diretório selecionado.
        (public / "index.php").write_text(
            "<?php if ($_SERVER['REQUEST_URI'] === '/fixture.txt') { return false; } "
            "if ($_SERVER['REQUEST_URI'] === '/ini') { echo ini_get('precision'); return; } http_response_code(404);",
            encoding="ascii",
        )
        (root / "private.txt").write_bytes(b"arquivo fora do document root")
        for name, cmd, cwd, extra in configs:
            with socket.socket() as port_socket:
                port_socket.bind(("127.0.0.1", 0))
                port = port_socket.getsockname()[1]
            endpoint = f"http://127.0.0.1:{port}"
            with tempfile.TemporaryFile() as log:
                run = subprocess.Popen([*cmd, "server", "-H", "127.0.0.1", "-p", str(port), "-d", str(public), *extra],
                                       cwd=cwd or root, env={**os.environ, "PHP": php},
                                       stdout=log, stderr=subprocess.STDOUT, **process_group)
                try:
                    deadline = monotonic() + 12
                    while True:
                        try:
                            with urlopen(endpoint + "/fixture.txt", timeout=1) as response:
                                if response.read() != b"Vereda e CakePHP":
                                    raise RuntimeError(f"{name}: conteúdo do document root divergente")
                                break
                        except URLError:
                            if run.poll() is not None or monotonic() >= deadline:
                                log.seek(0)
                                raise RuntimeError(f"{name}: servidor não respondeu: {log.read().decode(errors='replace')}")
                            sleep(0.15)
                    if extra:
                        with urlopen(endpoint + "/ini", timeout=2) as response:
                            if response.read() != b"9":
                                raise RuntimeError(f"{name}: não carregou o php.ini indicado")
                    with urlopen(Request(endpoint + "/fixture.txt", method="HEAD"), timeout=2) as response:
                        if response.status != 200 or response.read():
                            raise RuntimeError(f"{name}: resposta HEAD inesperada")
                    try:
                        with urlopen(endpoint + "/private.txt", timeout=2) as response:
                            if b"arquivo fora do document root" in response.read():
                                raise RuntimeError(f"{name}: arquivo fora do diretório público")
                    except HTTPError as error:
                        if error.code != 404:
                            raise
                finally:
                    if run.poll() is None:
                        if windows:
                            run.send_signal(signal.CTRL_BREAK_EVENT)
                        else:
                            os.killpg(run.pid, signal.SIGINT)
                        try:
                            run.wait(timeout=10)
                        except subprocess.TimeoutExpired:
                            run.kill()
                            run.wait(timeout=5)
                            raise
                with socket.socket() as probe:
                    probe.settimeout(1)
                    if probe.connect_ex(("127.0.0.1", port)) == 0:
                        raise RuntimeError(f"{name}: listener ainda aberto")
    print("Go e CakePHP: diretório público selecionado, php.ini, GET/HEAD e encerramento conferidos.")


def comparar_frankenphp(projeto, cake_root):
    """Executa os dois comandos server -f com o mesmo FrankenPHP no Docker."""
    import socket
    import tempfile
    from time import monotonic
    from urllib.error import URLError

    def docker(*args):
        return subprocess.run(["docker", *args], check=True, text=True, stdout=subprocess.PIPE,
                              timeout=40).stdout.strip()

    with tempfile.TemporaryDirectory(prefix="vereda-franken-") as directory:
        root = Path(directory).resolve()
        public = root / "public"
        public.mkdir()
        (public / "index.php").write_text("<?php echo 'franken-' . PHP_MAJOR_VERSION;", encoding="ascii")
        (public / "pauta.txt").write_text("pauta", encoding="ascii")
        arch = docker("version", "--format", "{{.Server.Arch}}")
        subprocess.run(["go", "build", "-o", str(root / "demo"), "."], cwd=projeto, check=True,
                       env={**os.environ, "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": arch}, timeout=420)
        for name, entry, args in (("Go", "/fixture/demo", []), ("CakePHP", "php85", ["bin/cake.php"])):
            app = Path(cake_root if name == "CakePHP" else projeto).resolve()
            mounts = ["--tmpfs", "/lab/tmp", "--tmpfs", "/lab/logs"] if name == "CakePHP" else []
            container = docker("create", "--init", "--stop-signal", "SIGINT", "-p", "127.0.0.1::8765",
                               "-v", f"{root}:/fixture:ro", "-v", f"{app}:/lab:ro", "-w", "/lab",
                               *mounts, "--entrypoint", entry,
                               "vereda-frankenphp:8.5", *args, "server", "-f", "-H", "0.0.0.0",
                               "-p", "8765", "-d", "/fixture/public")
            try:
                docker("start", container)
                port = int(docker("port", container, "8765/tcp").rsplit(":", 1)[1])
                endpoint = f"http://127.0.0.1:{port}"
                deadline = monotonic() + 35
                while True:
                    try:
                        with urlopen(endpoint + "/", timeout=3) as response:
                            if response.read() != b"franken-8":
                                raise RuntimeError(f"{name}: index.php não foi executado")
                        break
                    except (URLError, OSError):
                        if monotonic() > deadline or docker("inspect", "-f", "{{.State.Running}}", container) != "true":
                            raise
                        sleep(0.3)
                with urlopen(endpoint + "/pauta.txt", timeout=3) as response:
                    if response.read() != b"pauta":
                        raise RuntimeError(f"{name}: raiz pública incorreta")
                docker("stop", "-t", "10", container)
                code = docker("inspect", "-f", "{{.State.ExitCode}}", container)
                if code not in ("0", "130"):
                    raise RuntimeError(f"{name}: encerramento do servidor com código {code}")
                with socket.socket() as probe:
                    probe.settimeout(1)
                    if probe.connect_ex(("127.0.0.1", port)) == 0:
                        raise RuntimeError(f"{name}: porta ainda aberta após o encerramento")
            except Exception:
                print(docker("logs", "--tail", "12", container))
                raise
            finally:
                docker("rm", "-f", container)
    print("Go e CakePHP: server -f executou PHP, serviu arquivo estático e encerrou o FrankenPHP.")


def comparar_protecao_formulario(projeto, cake_root, php, php_args):
    """Compara formulários gerados e envios em sessões fictícias isoladas."""
    import tempfile

    fixtures = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"
    project = Path(projeto).resolve()
    with tempfile.TemporaryDirectory(prefix="vereda-form-protection-") as temp:
        temp = Path(temp)
        sessions = temp / "sessions"
        sessions.mkdir()
        result = subprocess.run([php, *php_args, str(fixtures / "form-protection-fixture.php"), str(sessions)],
                                cwd=cake_root, check=True, stdout=subprocess.PIPE, timeout=30)
        report = temp / "form-protection.json"
        report.write_bytes(result.stdout)
        overlay = temp / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(project / "form_protection_compare_test.go"):
                                                   str(fixtures / "form_protection_compare_test.go.txt")}}), encoding="utf-8")
        env = {**os.environ, "VEREDA_CAKE_FORM_PROTECTION_FIXTURE": str(report)}
        subprocess.run(["go", "test", "-overlay", str(overlay), "-run", "^TestComparacaoDeProtecaoDeFormulario$", "-count=1", "-v", "."],
                       cwd=project, env=env, check=True, timeout=120)
    print("Go e CakePHP: formulários na mesma ação, campos aninhados, valores fixos, ação desbloqueada, sessão e resposta de falha conferidos.")


def comparar_configuracao_logs(projeto, cake_root, php, php_args):
    """Confere níveis e escopos de log da instalação limpa com dados fictícios."""
    import tempfile

    fixtures = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"
    project = Path(projeto).resolve()
    with tempfile.TemporaryDirectory(prefix="vereda-log-config-") as temp:
        temp = Path(temp)
        logs = temp / "logs"
        logs.mkdir()
        run = subprocess.run([php, *php_args, str(fixtures / "log-config-fixture.php"), str(logs)],
                             cwd=cake_root, check=True, stdout=subprocess.PIPE, timeout=30)
        report = temp / "logs.json"
        report.write_bytes(run.stdout)
        overlay = temp / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(project / "log_config_compare_test.go"):
                                                   str(fixtures / "log_config_compare_test.go.txt")}}), encoding="utf-8")
        env = {**os.environ, "VEREDA_CAKE_LOG_CONFIG_FIXTURE": str(report)}
        subprocess.run(["go", "test", "-overlay", str(overlay), "-run", "^TestComparacaoDaConfiguracaoDeLogs$", "-count=1", "-v", "."],
                       cwd=project, env=env, check=True, timeout=120)
    print("Go e CakePHP: níveis e escopos dos destinos padrão, destino para todos os escopos e consulta SQLite conferidos.")


def comparar_configuracao_cache(projeto, cake_root, php, php_args):
    """Confere duração e isolamento dos perfis de cache em dois ambientes."""
    import tempfile

    fixtures = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"
    project = Path(projeto).resolve()
    with tempfile.TemporaryDirectory(prefix="vereda-cache-config-") as temp:
        temp = Path(temp)
        overlay = temp / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(project / "cache_config_compare_test.go"):
                                                   str(fixtures / "cache_config_compare_test.go.txt")}}), encoding="utf-8")
        for debug in ("true", "false"):
            cache_dir = temp / debug
            cache_dir.mkdir()
            run = subprocess.run([php, *php_args, str(fixtures / "cache-config-fixture.php"), str(cache_dir)],
                                 cwd=cake_root, env={**os.environ, "DEBUG": debug}, check=True, stdout=subprocess.PIPE, timeout=30)
            report = temp / f"cache-{debug}.json"
            report.write_bytes(run.stdout)
            env = {**os.environ, "APP_DEBUG": debug, "VEREDA_CAKE_CACHE_CONFIG_FIXTURE": str(report)}
            subprocess.run(["go", "test", "-overlay", str(overlay), "-run", "^TestComparacaoDaConfiguracaoDeCache$", "-count=1", "-v", "."],
                           cwd=project, env=env, check=True, timeout=120)
    print("Go e CakePHP: duração em debug e produção, arquivo compartilhado, prefixos, grupos, memória, perfil desativado e expiração conferidos.")


def comparar_configuracao_email(projeto, cake_root, php, php_args):
    """Compara a seleção do transporte e o envio de perfis ao SMTP local."""
    import tempfile

    fixtures = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"
    project = Path(projeto).resolve()
    with tempfile.TemporaryDirectory(prefix="vereda-email-config-") as temp:
        overlay = Path(temp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(project / "email_config_compare_test.go"):
                                                   str(fixtures / "email_config_compare_test.go.txt")}}), encoding="utf-8")
        env = {**os.environ, "VEREDA_CAKE_EMAIL_PHP": php, "VEREDA_CAKE_EMAIL_PHP_ARGS": json.dumps(php_args),
               "VEREDA_CAKE_EMAIL_ROOT": str(Path(cake_root).resolve()),
               "VEREDA_CAKE_EMAIL_FIXTURE": str(fixtures / "email-config-fixture.php")}
        subprocess.run(["go", "test", "-overlay", str(overlay), "-run", "^TestComparacaoDaConfiguracaoDeEmail$", "-count=1", "-v", "."],
                       cwd=project, env=env, check=True, timeout=120)
    print("Go e CakePHP: transporte escolhido por URL, perfil nomeado, envelope, cabeçalhos, corpo e recusa SMTP conferidos.")


def comparar_configuracao_bancos(projeto, cake_root, php, php_args):
    """Compara reutilização e isolamento de duas conexões nomeadas em SQLite."""
    import tempfile

    fixtures = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"
    project = Path(projeto).resolve()
    with tempfile.TemporaryDirectory(prefix="vereda-db-config-") as temp:
        temp = Path(temp)
        run = subprocess.run([php, *php_args, str(fixtures / "database-config-fixture.php")], cwd=cake_root,
                             check=True, stdout=subprocess.PIPE, timeout=30)
        report = temp / "bancos.json"
        report.write_bytes(run.stdout)
        overlay = temp / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(project / "database_config_compare_test.go"):
                                                   str(fixtures / "database_config_compare_test.go.txt")}}), encoding="utf-8")
        env = {**os.environ, "VEREDA_CAKE_DATABASE_CONFIG_FIXTURE": str(report)}
        subprocess.run(["go", "test", "-overlay", str(overlay), "-run", "^TestComparacaoDaConfiguracaoDeBancos$", "-count=1", "-v", "."],
                       cwd=project, env=env, check=True, timeout=120)
    print("Go e CakePHP: conexões nomeadas, dados isolados e cache de esquema antes e depois da atualização conferidos em SQLite.")


def comparar_configuracao_locale(projeto, cake_root, php, php_args):
    """Compara locale, tradução, formatação numérica e fuso do bootstrap."""
    import tempfile

    fixtures = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"
    project = Path(projeto).resolve()
    with tempfile.TemporaryDirectory(prefix="vereda-locale-config-") as temp:
        temp = Path(temp)
        overlay = temp / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(project / "locale_config_compare_test.go"):
                                                   str(fixtures / "locale_config_compare_test.go.txt")}}), encoding="utf-8")
        for locale, zone in (("en_US", "UTC"), ("pt_BR", "America/Sao_Paulo")):
            env = {**os.environ, "APP_DEFAULT_LOCALE": locale, "APP_DEFAULT_TIMEZONE": zone}
            run = subprocess.run([php, *php_args, str(fixtures / "locale-config-fixture.php"), str(project / "resources" / "locales")],
                                 cwd=cake_root, env=env, check=True, stdout=subprocess.PIPE, timeout=30)
            report = temp / f"{locale}.json"
            report.write_bytes(run.stdout)
            env["VEREDA_CAKE_LOCALE_FIXTURE"] = str(report)
            subprocess.run(["go", "test", "-overlay", str(overlay), "-run", "^TestComparacaoDaConfiguracaoDeLocale$", "-count=1", "-v", "."],
                           cwd=project, env=env, check=True, timeout=120)
    print("Go e CakePHP: locale, catálogo gettext, número decimal e fuso conferidos em en_US e pt_BR.")


def comparar_escopo_plugins(cake_root, php, php_args):
    """Compara o registro e a rota de um plugin fictício."""
    import tempfile

    root = Path(__file__).resolve().parents[1]
    fixture = root / "reference" / "cake-standard" / "plugin-fixture.php"
    with tempfile.TemporaryDirectory(prefix="vereda-plugin-") as directory:
        plugin = Path(directory)
        assets = plugin / "webroot"
        assets.mkdir()
        (assets / "fixture.css").write_text("body { color: blue; }", encoding="ascii")
        report = plugin / "cake.json"
        with report.open("wb") as output:
            subprocess.run([php, *php_args, str(fixture), str(plugin)], check=True, cwd=cake_root, stdout=output, timeout=30)
        env = {**os.environ, "VEREDA_CAKE_PLUGIN_FIXTURE": str(report)}
        subprocess.run(["go", "test", "./app", "-run", "^TestDependenciasEEscopoDePlugins$", "-count=1", "-v"],
                       env=env, cwd=root, check=True, timeout=90)
    print("Go e CakePHP: registro, rota e arquivo estático do plugin fictício conferidos.")


def comparar_compilacao_templates(project, cake_root, php, php_args):
    """Compara o aceite de uma página válida e a recusa de arquivos inválidos."""
    cake_root = Path(cake_root).resolve()
    stem = f"paridade_{uuid4().hex}"
    # O TwigView resolve o nome sem extensão, como `Pages/home`, igual ao Vereda.
    relative = f"Pages/{stem}"
    target = cake_root / "templates" / f"{relative}.twig"
    go_target = Path(project) / "templates" / f"{relative}.html"
    bad_template = f"Pages/{stem}_bad"
    cake_bad = cake_root / "templates" / f"{bad_template}.twig"
    go_bad = Path(project) / "templates" / "Pages" / f"{stem}_bad.html"
    cake = [php, *php_args, "bin/cake.php", "twig-view", "compile", "file"]
    go = ["go", "run", ".", "templates", "compile", "file"]

    def run(command, cwd, ok):
        process = subprocess.run(command, cwd=cwd, capture_output=True, text=True, encoding="utf-8", timeout=90)
        if (process.returncode == 0) != ok:
            raise RuntimeError(f"Compilação de {cwd} terminou com {process.returncode}:\n{process.stdout}\n{process.stderr}")

    created = []

    def write_fixture(path, content):
        with path.open("x", encoding="utf-8") as template:
            created.append(path)
            template.write(content)

    try:
        write_fixture(target, "<p>{{ name|upper }}</p>")
        run([*cake, relative], cake_root, True)
        write_fixture(go_target, "<p>{{.name}}</p>")
        run([*go, relative], project, True)
        run([*cake, f"Pages/{stem}_missing"], cake_root, False)
        run([*go, f"Pages/{stem}_missing"], project, False)
        write_fixture(cake_bad, "{% if true %}<p>Inválido</p>")
        write_fixture(go_bad, "{{if true}}<p>Inválido</p>")
        run([*cake, bad_template], cake_root, False)
        run([*go, bad_template], project, False)
        # Variantes por plugin: nome ausente e plugin desconhecido falham nos dois.
        cake_plugin = cake[:-1] + ["plugin"]
        go_plugin = go[:-1] + ["plugin"]
        run(cake_plugin, cake_root, False)
        run(go_plugin, project, False)
        run([*cake_plugin, f"Ausente{stem[:6]}"], cake_root, False)
        run([*go_plugin, f"Ausente{stem[:6]}"], project, False)
        # `all` compila a aplicação inteira depois de removido o arquivo inválido.
        for path in (cake_bad, go_bad):
            path.unlink(missing_ok=True)
        run(cake[:-1] + ["all"], cake_root, True)
        run(go[:-1] + ["all"], project, True)
    finally:
        for path in created:
            path.unlink(missing_ok=True)
    print("Go e CakePHP: compilação por página, por plugin e completa, e recusa de arquivo ausente, sintaxe inválida e plugin desconhecido conferidas.")


def comparar_filtros_templates(cake_root, php, php_args):
    """Renderiza os mesmos casos no TwigView do CakePHP e no pacote view do Go."""
    import tempfile

    root = Path(__file__).resolve().parents[1]
    fixture = root / "reference" / "cake-standard" / "twig-filters-fixture.php"
    with tempfile.TemporaryDirectory(prefix="vereda-twig-") as directory:
        report = Path(directory) / "cake.json"
        with report.open("wb") as output:
            subprocess.run([php, *php_args, str(fixture)], check=True, cwd=cake_root, stdout=output, timeout=60)
        env = {**os.environ, "VEREDA_CAKE_TWIG_FIXTURE": str(report)}
        subprocess.run(["go", "test", "./view", "-run", "^TestFiltrosComoTwigView$", "-count=1", "-v"],
                       env=env, cwd=root, check=True, timeout=120)
    print("Go e CakePHP: filtros e funções do TwigView conferidos caso a caso.")


def comparar_cache_engines(cake_root, imagem, redis, memcached):
    """Roda o mesmo roteiro nos engines de cache do CakePHP (num contêiner PHP
    com phpredis, memcached e apcu) e nos backends do pacote cache do Go."""
    import tempfile

    root = Path(__file__).resolve().parents[1]
    fixtures = root / "reference" / "cake-standard"
    redis_host, redis_port = redis.rsplit(":", 1)
    mem_host, mem_port = memcached.rsplit(":", 1)
    docker_host = lambda host: "host.docker.internal" if host in ("127.0.0.1", "localhost") else host
    with tempfile.TemporaryDirectory(prefix="vereda-cache-") as directory:
        cache_dir = Path(directory) / "cake"
        cache_dir.mkdir()
        report = Path(directory) / "cake.json"
        with report.open("wb") as output:
            subprocess.run(["docker", "run", "--rm", "-w", "/app",
                            "-v", f"{Path(cake_root).resolve()}:/app",
                            "-v", f"{fixtures}:/fixture", "-v", f"{cache_dir}:/cachedir",
                            imagem, "php", "/fixture/cache-engines-fixture.php",
                            docker_host(redis_host), redis_port, docker_host(mem_host), mem_port, "/cachedir"],
                           check=True, stdout=output, timeout=180)
        env = {**os.environ, "VEREDA_CAKE_CACHE_FIXTURE": str(report),
               "VEREDA_REDIS_URL": f"redis://{redis}/0", "VEREDA_MEMCACHED": memcached}
        subprocess.run(["go", "test", "./cache", "-run", "^TestEnginesComoCake$", "-count=1", "-v"],
                       env=env, cwd=root, check=True, timeout=180)
    print("Go e CakePHP: engines memory, apcu, file, redis, memcached e null conferidos passo a passo.")


def comparar_locks_engines(cake_root, imagem, redis, memcached):
    """Roda o roteiro de locks nos engines File, Redis, Memcached e Null do
    CakePHP (no contêiner com phpredis e memcached) e nos backends do pacote
    lock do Go; depois um processo CakePHP e o Go disputam o mesmo lock."""
    import shutil
    import tempfile

    root = Path(__file__).resolve().parents[1]
    redis_host, redis_port = redis.rsplit(":", 1)
    mem_host, mem_port = memcached.rsplit(":", 1)
    docker_host = lambda host: "host.docker.internal" if host in ("127.0.0.1", "localhost") else host
    with tempfile.TemporaryDirectory(prefix="vereda-locks-") as directory:
        # Cópia sem espaços no caminho: o teste Go divide o comando por espaços.
        fixtures = Path(directory) / "fixture"
        fixtures.mkdir()
        shutil.copy(root / "reference" / "cake-standard" / "lock-engines-fixture.php", fixtures)
        app = Path(cake_root).resolve()
        docker = ["docker", "run", "--rm", "-w", "/app", "-v", f"{app}:/app", "-v", f"{fixtures}:/fixture",
                  imagem, "php", "/fixture/lock-engines-fixture.php"]
        report = Path(directory) / "cake.json"
        with report.open("wb") as output:
            subprocess.run([*docker, "scenario", docker_host(redis_host), redis_port, docker_host(mem_host), mem_port,
                            "/tmp/locks"], check=True, stdout=output, timeout=180)
        env = {**os.environ, "VEREDA_CAKE_LOCK_FIXTURE": str(report),
               "VEREDA_REDIS_URL": f"redis://{redis}/0", "VEREDA_MEMCACHED": memcached,
               "VEREDA_CAKE_LOCK_DOCKER": " ".join(docker),
               "VEREDA_CAKE_LOCK_HOSTS": f"redis={docker_host(redis_host)}:{redis_port},memcached={docker_host(mem_host)}:{mem_port}"}
        if any(" " in str(p) for p in (app, fixtures)):
            raise SystemExit("o caminho da instalação CakePHP não pode ter espaços")
        subprocess.run(["go", "test", "./lock", "-run", "^(TestBackendsComoCake|TestLockEntreGoECake)$", "-count=1", "-v"],
                       env=env, cwd=root, check=True, timeout=300)
    print("Go e CakePHP: locks file, redis, memcached e null conferidos; Go e CakePHP disputaram o mesmo lock.")


def comparar_logs_engines(cake_root, php, php_args):
    """Roda o mesmo roteiro nos engines de log do CakePHP (ArrayLog, FileLog
    com rotação e descarte, ConsoleLog com e sem cor) e no pacote logging."""
    import tempfile

    root = Path(__file__).resolve().parents[1]
    fixture = root / "reference" / "cake-standard" / "log-engines-fixture.php"
    with tempfile.TemporaryDirectory(prefix="vereda-logs-") as directory:
        logs = Path(directory) / "cake"
        logs.mkdir()
        report = Path(directory) / "cake.json"
        with report.open("wb") as output:
            subprocess.run([php, *php_args, str(fixture), str(logs)], check=True, cwd=cake_root, stdout=output, timeout=120)
        env = {**os.environ, "VEREDA_CAKE_LOG_ENGINES_FIXTURE": str(report)}
        subprocess.run(["go", "test", "./logging", "-run", "^TestEnginesDeLogComoCake$", "-count=1", "-v"],
                       env=env, cwd=root, check=True, timeout=180)
    print("Go e CakePHP: linha, data, interpolação, rotação, descarte, console e memória conferidos.")


def comparar_smtp_auth(cake_root, php):
    """Passa o SmtpTransport do CakePHP e o mailer.SMTP pelos mesmos casos de
    AUTH contra o laboratório SMTP e compara as tentativas registradas."""
    root = Path(__file__).resolve().parents[1]
    env = {**os.environ, "VEREDA_CAKE_PHP": php, "VEREDA_CAKE_APP": str(Path(cake_root).resolve())}
    subprocess.run(["go", "test", "./mailer", "-run", "^TestAuthComoCake$", "-count=1", "-v"],
                   env=env, cwd=root, check=True, timeout=300)
    print("Go e CakePHP: escolha de PLAIN, LOGIN e XOAUTH2, recuo de PLAIN para LOGIN e recusas conferidos.")


def comparar_bake_controles(cake_root, php):
    """Compara os campos que o bake gera para cada tipo de coluna (texto,
    texto longo, booleano, inteiro, obrigatórios e opcionais) com o
    FormHelper::control() do CakePHP."""
    root = Path(__file__).resolve().parents[1]
    env = {**os.environ, "VEREDA_CAKE_PHP": php, "VEREDA_CAKE_APP": str(Path(cake_root).resolve())}
    subprocess.run(["go", "test", "./view", "-run", "^TestControlesDoBakeComoCake$", "-count=1", "-v"],
                   env=env, cwd=root, check=True, timeout=180)
    print("Go e CakePHP: text, textarea, checkbox e number, vazios e preenchidos, conferidos.")


CAKE_MIGRATION = """<?php
declare(strict_types=1);

use Migrations\\BaseMigration;

class CreateArticles extends BaseMigration
{
    public function up(): void
    {
        $this->execute('CREATE TABLE articles (id INTEGER PRIMARY KEY, title VARCHAR(100) NOT NULL)');
    }

    public function down(): void
    {
        $this->execute('DROP TABLE articles');
    }
}
"""

CAKE_SEED = """<?php
declare(strict_types=1);

use Migrations\\BaseSeed;

class ArticlesSeed extends BaseSeed
{
    public function run(): void
    {
        $this->execute("INSERT INTO articles (title) VALUES ('Olá')");
    }
}
"""

GO_MIGRATION = """package migrations

import "github.com/gabrielsouto/vereda/migrate"

func init() {
	Register(func(migrate.Dialect) migrate.Migration {
		return migrate.Migration{Version: 20260101000001, Name: "CreateArticles",
			Up:   []string{"CREATE TABLE articles (id INTEGER PRIMARY KEY, title VARCHAR(100) NOT NULL)"},
			Down: []string{"DROP TABLE articles"}}
	})
}
"""

GO_SEED = """package seeds

import (
	"context"

	"github.com/gabrielsouto/vereda/seed"
)

func init() {
	Register(seed.Seed{Name: "ArticlesSeed", Run: func(ctx context.Context, db seed.Executor) error {
		_, err := db.ExecContext(ctx, "INSERT INTO articles (title) VALUES ('Olá')")
		return err
	}})
}
"""


def comparar_seeds_padrao(projeto, cake_root, php, php_args):
    """Compara migrations e seeds do projeto gerado com o plugin Migrations do Cake em SQLite."""
    import re
    import sqlite3
    import tempfile

    project = Path(projeto).resolve()
    cake_root = Path(cake_root).resolve()
    created = []

    def fixture(path, content):
        path.parent.mkdir(parents=True, exist_ok=True)
        with path.open("x", encoding="utf-8", newline="\n") as handle:
            created.append(path)
            handle.write(content)

    with tempfile.TemporaryDirectory(prefix="vereda-seeds-", ignore_cleanup_errors=True) as directory:
        temp = Path(directory)
        bases = {"Go": temp / "go.sqlite", "CakePHP": temp / "cake.sqlite"}
        binary = temp / "app.exe"
        try:
            fixture(cake_root / "config" / "Migrations" / "20260101000001_CreateArticles.php", CAKE_MIGRATION)
            fixture(cake_root / "config" / "Seeds" / "ArticlesSeed.php", CAKE_SEED)
            fixture(project / "migrations" / "20260101000001_create_articles.go", GO_MIGRATION)
            fixture(project / "seeds" / "articles_seed.go", GO_SEED)
            subprocess.run(["go", "build", "-o", str(binary), "."], cwd=project, check=True, timeout=300)

            def executar(nome, *args, entrada=None):
                if nome == "Go":
                    env = {**os.environ, "APP_DB_DRIVER": "sqlite", "APP_DB_DSN": str(bases["Go"])}
                    comando, cwd = [str(binary), *args], project
                else:
                    env = {**os.environ, "DATABASE_URL": "sqlite:///" + bases["CakePHP"].as_posix()}
                    comando, cwd = [php, *php_args, "bin/cake.php", *args], cake_root
                r = subprocess.run(comando, cwd=cwd, env=env, input=entrada, capture_output=True,
                                   text=True, encoding="utf-8", timeout=120)
                if r.returncode != 0:
                    raise RuntimeError(f"{nome} {args}: {r.returncode}\n{r.stdout}\n{r.stderr}")
                return re.sub(r"\x1b\[[0-9;]*m", "", r.stdout)

            def json_de(saida):
                return json.loads(saida[saida.index("["):saida.rindex("]") + 1])

            def artigos(nome):
                db = sqlite3.connect(bases[nome])
                try:
                    return db.execute("SELECT COUNT(*) FROM articles").fetchone()[0]
                finally:
                    db.close()

            def iguais(rotulo, obter):
                valores = {nome: obter(nome) for nome in bases}
                if valores["Go"] != valores["CakePHP"]:
                    raise SystemExit(f"{rotulo}: Go {valores['Go']!r}, CakePHP {valores['CakePHP']!r}")
                print(f"{rotulo}: {valores['Go']!r}")
                return valores["Go"]

            def migracoes(nome):
                return [(m["status"], m["id"], m["name"]) for m in json_de(executar(nome, "migrations", "status", "-f", "json"))]

            def seeds(nome):
                return [(s["seedName"], s["plugin"], s["status"], s["idempotent"])
                        for s in json_de(executar(nome, "seeds", "status", "-f", "json"))]

            iguais("migrations status inicial", migracoes)
            for nome in bases:
                executar(nome, "migrations", "migrate")
            iguais("migrations status após migrate", migracoes)
            iguais("seeds status inicial", seeds)
            for nome in bases:
                executar(nome, "seeds", "run", entrada="n\n")
            iguais("artigos após recusar seeds run", artigos)
            for nome in bases:
                executar(nome, "seeds", "run", entrada="y\n")
            iguais("artigos após seeds run", artigos)
            iguais("seeds status após run", seeds)
            for nome in bases:
                executar(nome, "seeds", "run", entrada="y\n")
                executar(nome, "seeds", "run", "Articles")
            iguais("artigos após repetir sem --force", artigos)
            for nome in bases:
                executar(nome, "seeds", "run", "Articles", "--force")
            iguais("artigos após --force", artigos)
            for nome in bases:
                executar(nome, "seeds", "reset", "--seed", "Articles", entrada="n\n")
            iguais("seeds status após recusar reset", seeds)
            for nome in bases:
                executar(nome, "seeds", "reset", "--seed", "Articles", entrada="y\n")
            iguais("seeds status após reset", seeds)
            for nome in bases:
                saida = executar(nome, "seeds", "run", "Articles", "--dry-run")
                if "INSERT INTO articles" not in saida:
                    raise SystemExit(f"{nome}: dry-run não mostrou o INSERT.\n{saida}")
            iguais("artigos após dry-run", artigos)
            iguais("seeds status após dry-run", seeds)
            for nome in bases:
                executar(nome, "seeds", "run", "Articles", "--fake")
            iguais("artigos após --fake", artigos)
            iguais("seeds status após --fake", seeds)
            for nome in bases:
                executar(nome, "migrations", "reset", entrada="y\n")
            iguais("artigos após migrations reset", artigos)
            iguais("migrations status após reset", migracoes)
            iguais("seeds status após migrations reset", seeds)
            for nome in bases:
                executar(nome, "migrations", "rollback")
            iguais("migrations status após rollback", migracoes)
        finally:
            for path in created:
                path.unlink(missing_ok=True)
    print("Go e CakePHP: migrations migrate/status/rollback/reset e seeds run/status/reset conferidos.")


def comparar_postgres(projeto, cake_root, php, php_args):
    """Executa cada lado em um schema fictício exclusivo do PostgreSQL de teste."""
    import tempfile

    dsn = os.environ.get("VEREDA_POSTGRES_TEST_DSN")
    if not dsn:
        raise ValueError("defina VEREDA_POSTGRES_TEST_DSN com a URL da base fictícia")
    fixtures = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"
    project = Path(projeto).resolve()
    with tempfile.TemporaryDirectory(prefix="vereda-postgres-") as directory:
        temp = Path(directory)
        report = temp / "cake.json"
        with report.open("wb") as output:
            subprocess.run([php, *php_args, str(fixtures / "postgres-fixture.php")],
                           cwd=cake_root, check=True, stdout=output, timeout=30)
        overlay = temp / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(project / "postgres_compare_test.go"):
                                                   str(fixtures / "postgres_compare_test.go.txt")}}), encoding="utf-8")
        env = {**os.environ, "VEREDA_CAKE_POSTGRES_FIXTURE": str(report)}
        subprocess.run(["go", "test", "-overlay", str(overlay), "-run", "^TestComparacaoPostgreSQL$", "-count=1", "-v", "."],
                       cwd=project, env=env, check=True, timeout=150)
    print("Go e CakePHP: identidade, esquema, rollback de escrita e leitura da entidade conferidos no PostgreSQL.")


def comparar_instalacao_padrao(portas, producao=False):
    """Verifica a primeira navegação em apps novos do Composer e do Bake."""
    class Stylesheets(HTMLParser):
        def __init__(self, html):
            super().__init__()
            self.urls = []
            self.feed(html)

        def handle_starttag(self, tag, attrs):
            attrs = dict(attrs)
            href = attrs.get("href", "")
            if tag == "link" and attrs.get("rel") == "stylesheet" and href.startswith("/css/"):
                self.urls.append(href)

    def resposta(porta, caminho, status, tipo):
        try:
            res = urlopen(f"http://127.0.0.1:{porta}{caminho}", timeout=15)
        except HTTPError as erro:
            res = erro
        with res:
            recebido = res.headers.get_content_type()
            if res.status != status or recebido != tipo:
                raise SystemExit(f"{porta} {caminho}: {res.status} {recebido}, esperava {status} {tipo}")
            return res.read().decode("utf-8")

    for porta in portas:
        if producao:
            resposta(porta, "/", 404, "text/html")
            resposta(porta, "/pages/home", 404, "text/html")
            continue
        home = resposta(porta, "/", 200, "text/html")
        estilos = Stylesheets(home).urls
        if not estilos or not resposta(porta, estilos[0], 200, "text/css").strip():
            raise SystemExit(f"{porta}: a página inicial deveria carregar CSS local")
        resposta(porta, "/pages/home", 200, "text/html")
        resposta(porta, "/controller-inexistente/index", 404, "text/html")
    print("Go e CakePHP: página de demonstração desativada em produção." if producao else
          "Go e CakePHP: instalação nova com página inicial, CSS local, página por convenção e 404 em HTML.")


def comparar_bake_app(framework, cake_root, php, php_args, composer):
    """Bake de aplicações: estrutura, comando, template local e regeneração.

    Roda numa pasta temporária. O Go cria um módulo do zero; o CakePHP trabalha
    numa cópia da aplicação de referência, com vendor, e cria um plugin."""
    import os
    import shutil
    import tempfile

    framework = Path(framework).resolve()
    work = Path(tempfile.mkdtemp(prefix="vereda-bake-"))
    env = {**os.environ, "GOPROXY": "off", "GOFLAGS": "-mod=mod", "GOWORK": "off"}

    def run(name, command, cwd, stdin="", exit_code=0):
        result = subprocess.run(command, cwd=cwd, input=stdin, capture_output=True, text=True,
                                encoding="utf-8", timeout=300, env=env)
        if result.returncode != exit_code:
            raise SystemExit(f"{name} {command[1:]!r}: saída {result.returncode}, esperava {exit_code}\n"
                             f"{result.stdout}\n{result.stderr}")
        return result.stdout + result.stderr

    # Go: pasta vazia -> módulo compilável e comando executável.
    vereda = work / "vereda.exe"
    run("Go", ["go", "build", "-o", str(vereda), "./cmd/vereda"], framework)
    app = work / "minhaapp"
    run("Go", [str(vereda), "bake", "project", str(app), "--module", "example.com/minhaapp",
               "--replace", str(framework)], work)
    run("Go", [str(vereda), "bake", "project", str(app), "--module", "example.com/outra"], work, exit_code=1)
    for args in (["mod", "tidy"], ["vet", "./..."], ["test", "./..."]):
        run("Go", ["go", *args], app)
    if run("Go", ["go", "run", "./cmd/minhaapp", "hello"], app) != "hello: concluído.\n":
        raise SystemExit("Go: o comando hello do projeto gerado divergiu")
    run("Go", ["go", "tool", "vereda", "bake", "command", "report"], app)
    if run("Go", ["go", "run", "./cmd/minhaapp", "report"], app) != "report: concluído.\n":
        raise SystemExit("Go: o comando report gerado divergiu")
    template = (framework / "bake/templates/command/command.go.tmpl").read_text(encoding="utf-8")
    local = app / "bake/templates/command/command.go.tmpl"
    local.parent.mkdir(parents=True)
    local.write_text(template.replace('Summary: "Executa [[.Name]].",', 'Summary: "Relatório local.",'), encoding="utf-8")
    run("Go", ["go", "tool", "vereda", "bake", "command", "weekly"], app)
    commands = app / "cmd/minhaapp"
    if ("Relatório local." not in (commands / "weekly.go").read_text(encoding="utf-8")
            or "Relatório local." in (commands / "report.go").read_text(encoding="utf-8")
            or "Relatório local." in (commands / "weekly_test.go").read_text(encoding="utf-8")):
        raise SystemExit("Go: o template local alterou arquivos além do comando novo")
    report = commands / "report.go"
    edited = report.read_text(encoding="utf-8") + "// ajuste manual\n"
    report.write_text(edited, encoding="utf-8")
    for args in ([], ["--update"]):
        run("Go", ["go", "tool", "vereda", "bake", "command", "report", *args], app)
        if report.read_text(encoding="utf-8") != edited:
            raise SystemExit(f"Go: bake command {args} sobrescreveu o arquivo editado")
    run("Go", ["go", "tool", "vereda", "bake", "command", "report", "--force"], app)
    if "ajuste manual" in report.read_text(encoding="utf-8"):
        raise SystemExit("Go: --force manteve o arquivo editado")
    run("Go", ["go", "test", "./..."], app)
    print("Go: projeto, comando, template local e regeneração conferidos.")

    # CakePHP: cópia da aplicação de referência com vendor próprio.
    cake = work / "cake"
    shutil.copytree(Path(cake_root), cake, ignore=shutil.ignore_patterns("tmp", "logs"))
    for folder in ("logs", "tmp/cache/models", "tmp/cache/persistent", "tmp/cache/views", "tmp/sessions", "tmp/tests"):
        (cake / folder).mkdir(parents=True, exist_ok=True)
    bin_cake = [php, *php_args, "bin/cake.php"]
    run("CakePHP", [*bin_cake, "bake", "plugin", "Relatorios", "--composer", composer], cake, stdin="y\n")
    plugin_files = sorted((cake / "plugins/Relatorios").rglob("*.php"))
    if not plugin_files or "'Relatorios'" not in (cake / "config/plugins.php").read_text(encoding="utf-8"):
        raise SystemExit("CakePHP: bake plugin não criou nem registrou o plugin")
    for file in plugin_files:
        run("CakePHP", [php, *php_args, "-l", str(file)], cake)
    run("CakePHP", [*bin_cake, "bake", "command", "Report"], cake)
    run("CakePHP", [*bin_cake, "report"], cake)
    source = cake / "vendor/cakephp/bake/templates/bake/Command/command.twig"
    override = cake / "templates/plugin/Bake/Command/command.twig"
    override.parent.mkdir(parents=True)
    override.write_text(source.read_text(encoding="utf-8").replace("Command description here.", "Relatório local."),
                        encoding="utf-8")
    run("CakePHP", [*bin_cake, "bake", "command", "Weekly"], cake)
    php_commands = cake / "src/Command"
    if ("Relatório local." not in (php_commands / "WeeklyCommand.php").read_text(encoding="utf-8")
            or "Relatório local." in (php_commands / "ReportCommand.php").read_text(encoding="utf-8")
            or "Relatório local." in (cake / "tests/TestCase/Command/WeeklyCommandTest.php").read_text(encoding="utf-8")):
        raise SystemExit("CakePHP: o template local alterou arquivos além do comando novo")
    report = php_commands / "ReportCommand.php"
    edited = report.read_text(encoding="utf-8") + "// ajuste manual\n"
    report.write_text(edited, encoding="utf-8")
    run("CakePHP", [*bin_cake, "bake", "command", "Report"], cake, stdin="n\nn\n")
    if report.read_text(encoding="utf-8") != edited:
        raise SystemExit("CakePHP: a resposta n sobrescreveu o arquivo editado")
    run("CakePHP", [*bin_cake, "bake", "command", "Report", "--force"], cake)
    if "ajuste manual" in report.read_text(encoding="utf-8"):
        raise SystemExit("CakePHP: --force manteve o arquivo editado")
    run("CakePHP", [*bin_cake, "report"], cake)
    print("CakePHP: plugin, comando, template local e regeneração conferidos.")
    shutil.rmtree(work, ignore_errors=True)
    print("Go e CakePHP: estrutura gerada, comando executável, template local e preservação de edições conferidos.")


def comparar_jornal(portas):
    paths = [
        ("/journal/sobre", "display", "Sobre o jornal", '"jornal-sobre-v1"'),
        ("/journal-preview/criterios", "preview", "Critérios editoriais", '"jornal-criterios-v1"'),
    ]
    modified = "Wed, 09 Jul 2025 12:00:00 GMT"
    older = "Tue, 08 Jul 2025 12:00:00 GMT"

    def request(port, path, headers=None, method="GET"):
        req = Request(f"http://127.0.0.1:{port}{path}", headers={"Accept": "text/html", **(headers or {})}, method=method)
        try:
            response = urlopen(req, timeout=15)
        except HTTPError as error:
            response = error
        with response:
            return response.status, response.headers, response.read().decode("utf-8")

    for name, port in portas:
        for path, action, title, etag in paths:
            start = f"beforeFilter,startup,action:{action},beforeRender,"
            full = start + "render,afterFilter"
            cached = start + "afterFilter"
            status, headers, body = request(port, path)
            if status != 200 or f"<h1>{title}</h1>" not in body or headers.get("X-Controller-Trace") != full:
                raise SystemExit(f"{name}: página ou ordem em {path} divergente: HTTP {status} {headers} {body[:500]}")
            if (
                (headers.get("ETag"), headers.get("Last-Modified"), headers.get_all("Cache-Control"))
                != (etag, modified, ["public, no-cache"]) or headers.get("Set-Cookie") is not None
            ):
                raise SystemExit(f"{name}: cabeçalhos da página divergentes: {headers}")
            cases = [
                ({"If-None-Match": etag}, "GET", 304, cached),
                ({"If-None-Match": '"antigo", W/' + etag}, "GET", 304, cached),
                ({"If-Modified-Since": modified}, "GET", 304, cached),
                ({"If-Modified-Since": older}, "GET", 200, full),
                ({"If-None-Match": '"antigo"', "If-Modified-Since": modified}, "GET", 200, full),
                ({"If-None-Match": etag, "If-Modified-Since": older}, "GET", 304, cached),
                ({"If-None-Match": etag}, "HEAD", 304, cached),
            ]
            for conditions, method, expected, trace in cases:
                status, headers, body = request(port, path, conditions, method)
                content_ok = body == "" if expected == 304 else f"<h1>{title}</h1>" in body
                if status != expected or not content_ok or headers.get("X-Controller-Trace") != trace or headers.get("ETag") != etag:
                    raise SystemExit(f"{name}: revalidação {method} {path} {conditions} divergente: HTTP {status} {headers} {body[:500]}")
            status, headers, body = request(port, path + "?closed=1")
            if status != 403 or headers.get("X-Controller-Trace") != "beforeFilter" or body != "Página indisponível\n":
                raise SystemExit(f"{name}: interrupção em {path} divergente: HTTP {status} {headers} {body[:500]}")
        status, _, _ = request(port, "/journal/inexistente", {"If-None-Match": "*"})
        if status != 404:
            raise SystemExit(f"{name}: página fora do catálogo retornou HTTP {status}")
    print("Go e CakePHP: duas ações, ordem de callbacks, interrupção antecipada e revalidação por ETag e data conferidos.")


def comparar_politicas_http(portas):
    boundary = "vereda-lab-multipart"
    allowed = "https://redacao.example.org"
    upload = "/service/intake/upload"
    intake = "/service/intake/status"
    catalog = "/service/catalog/status"

    def send(browser, method, path, headers=None, body=None):
        request = Request(f"http://127.0.0.1:{browser.porta}{path}", data=body, method=method, headers=headers or {})
        try:
            response = browser.abrir(request, timeout=15)
        except HTTPError as error:
            response = error
        with response:
            return response.status, response.headers, response.read()

    def multipart(content):
        return (f'--{boundary}\r\nContent-Disposition: form-data; name="attachment"; filename="pauta.txt"\r\n'
                f'Content-Type: text/plain\r\n\r\n').encode() + content + f'\r\n--{boundary}--\r\n'.encode()

    for name, port in portas:
        browser = Navegador(port, LIA)
        _, token = browser.formulario("/articles/add")
        headers = {"Accept": "application/json", "Content-Type": f"multipart/form-data; boundary={boundary}", "X-CSRF-Token": token}
        content = b"rascunho ficticio\n" * 1500
        status, _, body = send(browser, "POST", upload, headers, multipart(content))
        if status != 200 or json.loads(body) != {"filename": "pauta.txt", "bytes": len(content), "sha256": sha256(content).hexdigest()}:
            raise SystemExit(f"{name}: recibo de upload HTTP {status} {body[:500]!r}")
        for size in (65 << 10, 130 << 10):
            status, _, body = send(browser, "POST", upload, headers, multipart(b"x" * size))
            if status != 413:
                raise SystemExit(f"{name}: upload excedido retornou HTTP {status} {body[:500]!r}")
        without_file = (f'--{boundary}\r\nContent-Disposition: form-data; name="label"\r\n\r\n'
                        f'rascunho\r\n--{boundary}--\r\n').encode()
        status, _, body = send(browser, "POST", upload, headers, without_file)
        if status != 422 or json.loads(body) != {"errors": {"attachment": {"_required": "Informe o arquivo"}}}:
            raise SystemExit(f"{name}: upload sem arquivo retornou HTTP {status} {body[:500]!r}")

        cookie = "; ".join(f"{item.name}={item.value}" for item in browser.cookies)
        if send(browser, "GET", "/admin/articles")[0] != 200 or send(browser, "GET", "/users/logout")[0] != 302:
            raise SystemExit(f"{name}: não foi possível verificar a sessão antes do logout")
        replay = Navegador(port)
        status, response, _ = send(replay, "GET", "/admin/articles", {"Cookie": cookie})
        if status != 302 or urlparse(response.get("Location", "")).path != "/users/login":
            raise SystemExit(f"{name}: a sessão reapresentada retornou HTTP {status}")

        client = Navegador(port)
        for origin, method, request_headers, expected in [
            (allowed, "GET", "x-request-id", 204),
            ("https://outra.example.org", "GET", "x-request-id", 403),
            (allowed, "DELETE", "x-request-id", 403),
            (allowed, "GET", "x-outro", 403),
        ]:
            status, response, body = send(client, "OPTIONS", intake, {
                "Origin": origin, "Access-Control-Request-Method": method, "Access-Control-Request-Headers": request_headers,
            })
            if status != expected or (expected == 204 and (
                body or response.get("Access-Control-Allow-Origin") != allowed or
                response.get("Access-Control-Allow-Methods") != "GET" or
                "x-request-id" not in response.get("Access-Control-Allow-Headers", "").lower()
            )) or (expected == 403 and response.get("Access-Control-Allow-Origin")):
                raise SystemExit(f"{name}: preflight divergente HTTP {status} {response}")
        for path, scope, limit in [(intake, "intake", 2), (catalog, "catalog", 4)]:
            for i in range(limit + 1):
                status, response, body = send(client, "GET", path, {"Origin": allowed})
                if i == limit:
                    if status != 429 or not 1 <= int(response.get("Retry-After", "0")) <= 60:
                        raise SystemExit(f"{name}: {scope} deveria limitar o pedido {i+1}: HTTP {status}")
                elif status != 200 or json.loads(body) != {"scope": scope}:
                    raise SystemExit(f"{name}: {scope} recusou antes de esgotar sua cota: HTTP {status} {body[:500]!r}")
                if (response.get("Access-Control-Allow-Origin") == allowed) != (scope == "intake"):
                    raise SystemExit(f"{name}: cabeçalho CORS vazou ou faltou em {scope}")
    print("Go e CakePHP: upload com limites, revogação da sessão e CORS e cotas por escopo conferidos.")


def comparar_perfil(portas, enabled):
    def verificar(port, article):
        route = "/diagnostics/profile?article=" + article
        if not enabled:
            try:
                response = urlopen(Request(f"http://127.0.0.1:{port}{route}", headers={"Accept": "application/json"}), timeout=15)
            except HTTPError as exc:
                response = exc
            with response:
                assert response.status == 404 and b'"duration_us"' not in response.read()
            return
        body, headers = chamar(port, route)
        assert body["request_id"] and body["request_id"] == headers["X-Request-ID"], body
        assert headers["Cache-Control"] == "private, no-store", headers
        assert body["route"] == "GET /diagnostics/profile" and body["action"] == "Diagnostics.profile", body
        assert len(body["queries"]) == 1 and "articles.id =" in body["queries"][0]["statement"], body
        assert body["duration_us"] >= body["queries"][0]["duration_us"] >= 0, body
        assert body["cache"] == [
            {"config": "profile", "key": "article-" + article, "hit": hit} for hit in (False, True)
        ], body
        return body["request_id"]

    for _, port in portas:
        with ThreadPoolExecutor(max_workers=2) as executor:
            first, second = executor.map(lambda article: verificar(port, article), ("10", "20"))
        if enabled:
            assert first != second
    print(f"Go e CakePHP: diagnóstico {'por requisição' if enabled else 'inacessível'} conferido.")


def comparar_diagnosticos(portas, log_paths):
    policy = "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
    expected_headers = {
        "Content-Security-Policy": policy, "X-Content-Type-Options": "nosniff",
        "X-Frame-Options": "DENY", "Referrer-Policy": "same-origin",
    }
    for name, port in portas:
        ids = set()
        errors = []
        browser = Navegador(port)

        def request(path, accept, method="GET", extra=None):
            url = f"http://127.0.0.1:{port}/diagnostics/{path}"
            req = Request(url, method=method, headers={"Accept": accept, **(extra or {})})
            try:
                response = browser.abrir(req, timeout=15)
            except HTTPError as error:
                response = error
            with response:
                request_id = response.headers.get("X-Request-ID")
                if not request_id or not re.fullmatch(r"[A-Za-z0-9]{24,64}", request_id) or request_id in ids:
                    raise SystemExit(f"{name}: identificador ausente ou repetido em {path}")
                ids.add(request_id)
                for key, value in expected_headers.items():
                    actual = response.headers.get(key)
                    if key == "X-Frame-Options" and actual:
                        actual = actual.upper()
                    if actual != value:
                        raise SystemExit(f"{name}: {key} inesperado em {path}: {response.headers}")
                return response.status, response.headers, response.read().decode("utf-8"), request_id

        status, _, body, _ = request("ok", "text/html")
        if status != 200 or "<h1>Diagnóstico HTTP</h1>" not in body:
            raise SystemExit(f"{name}: diagnóstico normal: HTTP {status} {body[:500]}")
        for path, code, message in [
            ("domain", 409, "A revisão já foi encerrada."),
            ("panic", 500, "Erro interno"),
        ]:
            for accept in ("application/json", "text/html"):
                status, headers, body, request_id = request(path, accept)
                if status != code or headers.get_content_type() != accept or headers.get("Cache-Control") != "private, no-store":
                    raise SystemExit(f"{name}: {path} em {accept}: HTTP {status} {headers} {body[:500]}")
                if "estado interno" in body or "detalhe privado" in body:
                    raise SystemExit(f"{name}: a resposta {path} expôs detalhes internos")
                if accept == "application/json":
                    if json.loads(body) != {"error": message}:
                        raise SystemExit(f"{name}: erro JSON divergente em {path}: {body}")
                elif f"<h1>{message}</h1>" not in body or request_id not in body:
                    raise SystemExit(f"{name}: página do erro {path} não exibiu mensagem e referência")
                errors.append((request_id, code, path))
        status, headers, _, request_id = request("domain", "application/json;q=0.5, text/html;q=1.0")
        if status != 409 or headers.get_content_type() != "text/html":
            raise SystemExit(f"{name}: o erro não respeitou a preferência por HTML")
        errors.append((request_id, status, "domain"))
        status, headers, _, _ = request("secure?q=1%2B2", "text/html", extra={"X-Forwarded-Proto": "https"})
        if status != 308 or headers.get("Location") != "https://cms.example.org/diagnostics/secure?q=1%2B2" or headers.get("Strict-Transport-Security"):
            raise SystemExit(f"{name}: redirecionamento HTTPS inesperado: HTTP {status} {headers}")
        status, _, body, _ = request("secure", "application/json", "POST")
        if status != 400 or json.loads(body) != {"error": "Use HTTPS"}:
            raise SystemExit(f"{name}: POST em HTTP deveria ser recusado, retornou {status} {body[:500]}")

        path = log_paths.get(name)
        if path:
            content = Path(path).read_text(encoding="utf-8", errors="replace")
            for request_id, code, endpoint in errors:
                if not any(request_id in line and f"status={code}" in line and f"/diagnostics/{endpoint}" in line for line in content.splitlines()):
                    raise SystemExit(f"{name}: log não registrou {request_id} com status {code} na rota {endpoint}")
    print("Go e CakePHP: CSP, cabeçalhos, HTTPS e erros HTML/JSON correlacionados conferidos.")


def comparar_resumo_editorial(portas, artigos):
    english = {
        "locale": "en-US", "title": "Editorial summary", "calendar": "Editorial calendar",
        "estimated_views": "12,345", "number": "1,234.56", "budget": "R$ 1,234.56", "date": "02/28/2025 21:30",
        "week_start": "2025-02-23", "next_review": "2025-03-31T09:00:00-04:00",
    }
    portuguese = {
        "locale": "pt-BR", "title": "Resumo editorial", "calendar": "Editorial calendar",
        "estimated_views": "12.345", "number": "1.234,56", "budget": "R$ 1.234,56", "date": "28/02/2025 23:30",
        "week_start": "2025-02-24", "next_review": "2025-03-31T09:00:00-03:00",
    }
    for name, port in portas:
        for locale, expected, noun in [("en-US", english, "article"), ("pt-BR", portuguese, "artigo"), ("fr-FR", english, "article")]:
            for selected, count in [("", len(artigos)), ("&article=10", int(bool(artigos))), ("&article=999999", 0)]:
                path = f"/editorial-summary?locale={locale}{selected}"
                ending = "" if count == 1 or (count == 0 and locale == "pt-BR") else "s"
                want = {**expected, "articles": f"{count} {noun}{ending}"}
                actual = consultar(port, path)
                if actual != want:
                    raise SystemExit(f"{name}: resumo localizado em {path}: {actual!r}, esperava {want!r}")
        actual = consultar(port, "/editorial-summary?article=zero", status=422)
        if actual != {"error": "ID de artigo inválido"}:
            raise SystemExit(f"{name}: filtro inválido retornou {actual!r}")
    print("Go e CakePHP: domínio, plural, fallback, números, BRL, datas e recorrência conferidos em dois idiomas.")


def comparar_cliente_http(portas):
    for name, port in portas:
        for scenario, status, attempts, outcome in [
            ("ok", 200, 1, "response"),
            ("retry", 200, 2, "response"),
            ("unavailable", 404, 1, "response"),
            ("redirect", 302, 1, "response"),
            ("timeout", 0, 1, "timeout"),
            ("cancel", 0, 0, "canceled"),
            ("certificate", 0, 1, "certificate"),
        ]:
            expected = {"status": status, "attempts": attempts, "outcome": outcome}
            if status == 200:
                expected["header"] = "vereda-lab"
            actual = consultar(port, f"/network-check/{scenario}")
            if actual != expected:
                raise SystemExit(f"{name}: cliente HTTP em {scenario}: {actual!r}, esperava {expected!r}")
    print("Go e CakePHP: sucesso, 404, redirect, certificado, timeout, cancelamento prévio e tentativas conferidos.")


def comparar_acesso(portas, artigos):
    root = "/api/access/articles"
    summaries = [{key: article[key] for key in ("id", "title", "user_id")} for article in artigos]
    by_id = {article["id"]: article for article in summaries}

    def basic(email, password=SENHA):
        return "Basic " + b64encode(f"{email}:{password}".encode("utf-8")).decode("ascii")

    for name, port in portas:
        empty = Navegador(port)
        lia = Navegador(port, LIA)

        def get(browser, path, status, expected, authorization=None):
            request = Request(f"http://127.0.0.1:{port}{path}", headers={"Accept": "application/json"})
            if authorization is not None:
                request.add_header("Authorization", authorization)
            try:
                response = browser.abrir(request, timeout=15)
            except HTTPError as error:
                response = error
            with response:
                actual = json.load(response)
                if response.status != status or actual != expected:
                    raise SystemExit(f"{name}: {path}: HTTP {response.status} {actual!r}, esperava {status} {expected!r}")
                if response.headers.get("Cache-Control") != "private, no-store":
                    raise SystemExit(f"{name}: dados de acesso sem política de cache privada")
                if status == 401 and response.headers.get("WWW-Authenticate") != 'Basic realm="Vereda CMS"':
                    raise SystemExit(f"{name}: HTTP 401 sem desafio Basic")

        unauthorized = {"error": "Autenticação necessária"}
        forbidden = {"error": "Acesso negado"}
        get(empty, root, 401, unauthorized)
        get(empty, root + "/10", 401, unauthorized)
        for browser, header, method, owner, can_view, denied in [
            (lia, None, "session", 7, 10, 20),
            (empty, basic(RUI), "basic", 9, 20, 10),
            (lia, basic(RUI), "basic", 9, 20, 10),
        ]:
            get(browser, root, 200, {"method": method, "articles": [a for a in summaries if a["user_id"] == owner]}, header)
            get(browser, root + f"/{can_view}", 200, {"method": method, "article": by_id[can_view]}, header)
            get(browser, root + f"/{denied}", 403, forbidden, header)
            get(browser, root + "/999999", 404, {"error": "Recurso não encontrado"}, header)
        get(lia, root, 401, unauthorized, basic(RUI, "incorreta"))
        get(lia, root, 401, unauthorized, "Basic @invalid@")
        get(empty, root, 401, unauthorized)
        get(lia, root, 200, {"method": "session", "articles": [a for a in summaries if a["user_id"] == 7]})
    print("Go e CakePHP: sessão, Basic, precedência, desafio 401 e visibilidade por autor conferidos.")


class Tokens(HTMLParser):
    """Reduz o HTML a tags, atributos e texto, sem espaços de indentação e com entidades decodificadas.
    Assim o &#39; do Go e o &#039; do PHP, ou a quebra de linha entre <li>, não contam como diferença."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.saida = []
        self._oculto = False

    def handle_decl(self, decl):
        self.saida.append(("decl", decl.lower()))

    def handle_starttag(self, tag, attrs):
        # O FormHelper põe o token CSRF numa <div hidden> que o Go não precisa.
        if tag == "div" and any(nome == "hidden" for nome, _ in attrs):
            self._oculto = True
            return
        if self._oculto:
            return
        self.saida.append(("abre", tag, tuple(sorted(attrs))))

    def handle_endtag(self, tag):
        if self._oculto:
            if tag == "div":
                self._oculto = False
            return
        self.saida.append(("fecha", tag))

    def handle_data(self, data):
        texto = " ".join(data.split())
        if texto and not self._oculto:
            self.saida.append(("texto", texto))


def pagina(porta, caminho, accept=None):
    """GET com o Accept indicado; devolve (status, tipo, conteúdo normalizado)."""
    pedido = Request(f"http://127.0.0.1:{porta}{caminho}")
    if accept is not None:
        pedido.add_header("Accept", accept)
    try:
        resposta = urlopen(pedido, timeout=15)
    except HTTPError as erro:
        resposta = erro
    with resposta:
        tipo = resposta.headers.get_content_type()
        corpo = resposta.read().decode("utf-8")
    if tipo == "application/json":
        return resposta.status, tipo, json.loads(corpo)
    tokens = Tokens()
    tokens.feed(corpo)
    return resposta.status, tipo, tokens.saida


NAVEGADOR = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"

# Caminho, Accept e status esperado. Sem Accept explícito, o pedido sai sem o cabeçalho.
PAGINAS_HTML = [
    ("/articles", NAVEGADOR, 200), ("/articles", None, 200), ("/articles", "*/*", 200),
    ("/articles?limit=1", NAVEGADOR, 200), ("/articles?page=2&limit=1", NAVEGADOR, 200),
    ("/articles?page=3&limit=1", NAVEGADOR, 200), ("/articles?page=4&limit=1", NAVEGADOR, 404),
    ("/articles/primeira-pauta", NAVEGADOR, 200), ("/articles/mapa-da-feira", None, 200),
    ("/articles/artigo-inexistente", NAVEGADOR, 404),
    ("/articles", "text/html, application/json;q=0.9", 200),
    ("/articles", "text/html;q=0.9, application/json", 200),
    ("/articles/notas-de-campo", "application/json", 200),
]


def comparar_html(portas, casos=PAGINAS_HTML):
    for caminho, accept, status in casos:
        respostas = [pagina(porta, caminho, accept) for _, porta in portas]
        if respostas[0][0] != status:
            raise SystemExit(f"Go: HTTP {respostas[0][0]} em {caminho} com Accept {accept!r}, esperava {status}")
        if respostas[0] != respostas[1]:
            raise SystemExit(f"HTML divergente em {caminho} com Accept {accept!r}:\nGo {respostas[0]!r}\nCakePHP {respostas[1]!r}")
    tipos = {r for r in (pagina(portas[0][1], c, a)[1] for c, a, _ in casos)}
    print(f"Go e CakePHP: {len(casos)} pedidos por navegador ou API com o mesmo status, tipo ({', '.join(sorted(tipos))}) e conteúdo.")


def comparar_links_artigo(portas):
    href = "/articles/primeira-pauta"
    for nome, porta in portas:
        status, tipo, tokens = pagina(porta, "/tags/view/1", NAVEGADOR)
        if status != 200 or tipo != "text/html":
            raise SystemExit(f"{nome}: a ficha da tag respondeu HTTP {status} ({tipo})")
        destinos = {(t[1], valor) for t in tokens if t[0] == "abre"
                    for atributo, valor in t[2] if atributo in ("href", "action")}
        esperados = {("a", href), ("a", "/articles/edit/primeira-pauta"),
                     ("form", "/articles/delete/primeira-pauta")}
        if not esperados <= destinos:
            raise SystemExit(f"{nome}: links do artigo relacionado incorretos em /tags/view/1")
        if pagina(porta, href, NAVEGADOR)[0] != 200:
            raise SystemExit(f"{nome}: o link do artigo relacionado não abre")
    print("Go e CakePHP: os três destinos usam o slug na ficha da tag e o link Ver abre o artigo.")


class Formulario(HTMLParser):
    """Extrai o que o usuário vê e envia num formulário, sem os atributos de marcação
    que cada framework escolhe (o FormHelper acrescenta data-validity-message e oninvalid,
    e o token CSRF do Cake é um campo oculto que o Go não usa)."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.itens = []
        self._texto = None
        self._opcao = None

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        classes = a.get("class", "")
        if tag == "form":
            self.itens.append(("form", a.get("method"), a.get("action")))
        elif tag == "div" and classes.startswith("input "):
            self.itens.append(("campo", classes))
        elif tag == "div" and classes in ("error-message", "message success", "message error"):
            self._texto = [classes, a.get("id"), ""]
        elif tag == "input" and a.get("type") != "hidden":
            self.itens.append(("input", a.get("name"), a.get("type"), a.get("value") or "", "form-error" in classes))
        elif tag == "select":
            self.itens.append(("select", a.get("name"), "form-error" in classes))
        elif tag == "option":
            self._opcao = [a.get("value"), "selected" in a, ""]
        elif tag == "button":
            self._texto = ["button", None, ""]

    def handle_data(self, data):
        if self._texto is not None:
            self._texto[2] += data
        if self._opcao is not None:
            self._opcao[2] += data

    def handle_endtag(self, tag):
        if tag in ("div", "button") and self._texto is not None:
            self.itens.append(("texto", self._texto[0], self._texto[1], " ".join(self._texto[2].split())))
            self._texto = None
        elif tag == "option" and self._opcao is not None:
            self.itens.append(("option", *self._opcao[:2], " ".join(self._opcao[2].split())))
            self._opcao = None


class SemRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


class Navegador:
    """Um cliente com cookies próprios, que não segue redirects e envia os
    cabeçalhos Sec-Fetch-Site e Origin de um navegador."""

    def __init__(self, porta, email=None):
        self.porta = porta
        self.cookies = CookieJar()
        self.abrir = build_opener(HTTPCookieProcessor(self.cookies), SemRedirect).open
        if email:
            self.entrar(email)

    def entrar(self, email, senha=SENHA):
        status, cab, _ = self.enviar({"email": email, "password": senha}, caminho="/users/login")
        if status != 302:
            raise SystemExit(f"Login de {email} na porta {self.porta}: HTTP {status}")
        return cab

    def pedir(self, caminho, campos=None, site="same-origin", accept=NAVEGADOR):
        dados = None if campos is None else urlencode(campos, doseq=True).encode()
        pedido = Request(f"http://127.0.0.1:{self.porta}{caminho}", data=dados)
        pedido.add_header("Accept", accept)
        if dados is not None:
            pedido.add_header("Sec-Fetch-Site", site)
            origem = f"http://127.0.0.1:{self.porta}" if site == "same-origin" else "http://outro-site.example"
            pedido.add_header("Origin", origem)
        try:
            resposta = self.abrir(pedido, timeout=15)
        except HTTPError as erro:
            resposta = erro
        with resposta:
            return resposta.status, resposta.headers, resposta.read().decode("utf-8")

    def tela_formulario(self, caminho):
        status, _, corpo = self.pedir(caminho)
        if status != 200:
            raise SystemExit(f"GET {caminho} na porta {self.porta}: HTTP {status}")
        return corpo

    def formulario(self, caminho="/articles/add"):
        """GET na tela; devolve os itens do formulário e o token CSRF, se houver."""
        corpo = self.tela_formulario(caminho)
        token = re.search(r'name="_csrfToken"[^>]*value="([^"]+)"', corpo)
        return itens(corpo), (token.group(1) if token else None)

    def enviar(self, campos, site="same-origin", caminho="/articles/add", tela=None):
        """Abre a tela, coleta os tokens e envia o formulário."""
        corpo = self.tela_formulario(tela or caminho)
        if site == "same-origin":
            tokens = re.findall(r'name="(_csrfToken|_formToken|_Token\[[a-zA-Z]+\])"[^>]*value="([^"]*)"', corpo)
            campos = {**{nome: unescape(valor) for nome, valor in tokens}, **campos}
        return self.pedir(caminho, campos, site)


def itens(corpo):
    f = Formulario()
    f.feed(corpo)
    return f.itens


FORMULARIOS_INVALIDOS = [
    ("título vazio", {"title": ""}),
    ("campos ausentes", {}),
    ("título curto com aspas", {"title": 'Nota "x"', "tag_string": "go"}),
    ("slug repetido", {"title": "Mapa da Feira!"}),
    ("user_id no corpo é ignorado", {"title": "Curto", "user_id": "99"}),
]


def comparar_formulario(portas):
    navegadores = [Navegador(porta, LIA) for _, porta in portas]
    vazios = [n.formulario()[0] for n in navegadores]
    if vazios[0] != vazios[1]:
        raise SystemExit(f"Formulário vazio divergente:\nGo {vazios[0]!r}\nCakePHP {vazios[1]!r}")

    for caso, campos in FORMULARIOS_INVALIDOS:
        respostas = [n.enviar(campos) for n in navegadores]
        if [r[0] for r in respostas] != [200, 200]:
            raise SystemExit(f"'{caso}': HTTP {[r[0] for r in respostas]}, esperava 200 nas duas")
        a, b = (itens(r[2]) for r in respostas)
        if a != b:
            raise SystemExit(f"Formulário divergente em '{caso}':\nGo {a!r}\nCakePHP {b!r}")
        if ("texto", "message error", None, "Não foi possível salvar o artigo.") not in a:
            raise SystemExit(f"'{caso}': faltou o Flash de erro: {a!r}")
    print(f"Go e CakePHP: formulário vazio e {len(FORMULARIOS_INVALIDOS)} envios inválidos com os mesmos campos, valores, erros e Flash.")

    for n in navegadores:
        status, _, _ = n.enviar({"title": "Envio de outro site", "user_id": "9"}, site="cross-site")
        if status != 403:
            raise SystemExit(f"Porta {n.porta}: POST de outro site recebeu HTTP {status}, esperava 403")
        for campos in ({"title": "Envio sem token"}, {"title": "Envio com token incorreto", "_csrfToken": "incorreto"}):
            status, _, _ = n.pedir("/articles/add", campos)
            if status != 403:
                raise SystemExit(f"Porta {n.porta}: POST com token ausente ou incorreto recebeu HTTP {status}, esperava 403")
    print("Go e CakePHP: origem cruzada, token ausente e token incorreto recebem HTTP 403.")

    criados = []
    try:
        for (nome, _), n, titulo in zip(portas, navegadores, ["Formulário do Go", "Formulário do Cake"]):
            status, cabecalhos, _ = n.enviar({"title": titulo, "user_id": "9"})
            criados.append(titulo)
            if status != 302 or urlparse(cabecalhos.get("Location", "")).path != "/articles":
                raise SystemExit(f"{nome}: envio válido recebeu HTTP {status} {cabecalhos.get('Location')!r}")
        # As duas listas mostram os dois artigos novos e o Flash de sucesso de cada aplicação.
        paginas = [n.pedir("/articles") for n in navegadores]
        tokens = []
        for status, _, corpo in paginas:
            t = Tokens()
            t.feed(corpo)
            tokens.append(t.saida)
        if tokens[0] != tokens[1] or ("texto", "Artigo salvo.") not in tokens[0]:
            raise SystemExit(f"Lista depois do redirect divergente:\nGo {tokens[0]!r}\nCakePHP {tokens[1]!r}")
        repetida = [n.pedir("/articles")[2] for n in navegadores]
        if any("Artigo salvo." in corpo for corpo in repetida):
            raise SystemExit("O Flash apareceu de novo na segunda visita")
        print("Go e CakePHP: envio válido redireciona com 302, a lista mostra 'Artigo salvo.' uma única vez.")
    finally:
        if criados:
            lista = ", ".join("N'" + t.replace("'", "''") + "'" for t in criados)
            excluir_artigos_teste(f"title IN ({lista})")
            print(f"Artigos de teste removidos: {', '.join(criados)}.")


def comparar_crud(portas):
    """Edição e exclusão pelo navegador, alternando a aplicação que escreve e a que confere."""
    navegadores = [Navegador(porta, RUI) for _, porta in portas]  # autor de "Mapa da feira"
    original = consultar(portas[0][1], "/articles/mapa-da-feira")

    telas = [n.formulario("/articles/edit/mapa-da-feira")[0] for n in navegadores]
    if telas[0] != telas[1]:
        raise SystemExit(f"Tela de edição divergente:\nGo {telas[0]!r}\nCakePHP {telas[1]!r}")
    invalidos = [n.enviar({"title": "Curto"}, caminho="/articles/edit/mapa-da-feira") for n in navegadores]
    a, b = (itens(r[2]) for r in invalidos)
    if [r[0] for r in invalidos] != [200, 200] or a != b:
        raise SystemExit(f"Edição inválida divergente:\nGo {a!r}\nCakePHP {b!r}")

    try:
        # O Go edita e as duas leem; depois o Cake desfaz e as duas leem de novo.
        for (nome, _), n, titulo, autor in [
            (portas[0], navegadores[0], "Mapa da feira de sábado", "9"),
            (portas[1], navegadores[1], original["title"], str(original["user_id"])),
        ]:
            # O user_id do corpo é ignorado: o autor continua rui (9).
            status, cabecalhos, _ = n.enviar({"title": titulo, "user_id": "7"}, caminho="/articles/edit/mapa-da-feira")
            if status != 302 or urlparse(cabecalhos.get("Location", "")).path != "/articles":
                raise SystemExit(f"{nome}: edição válida recebeu HTTP {status}")
            lidos = [consultar(porta, "/articles/mapa-da-feira") for _, porta in portas]
            if lidos[0] != lidos[1] or lidos[0]["title"] != titulo or str(lidos[0]["user_id"]) != autor:
                raise SystemExit(f"Leitura depois da edição feita por {nome}: {lidos!r}")
    finally:
        sqlcmd_sa("UPDATE articles SET title = N'Mapa da feira', user_id = 9 WHERE slug = N'mapa-da-feira';")
    print("Go e CakePHP: tela de edição e erro iguais; a edição feita por um aparece igual no outro, e o slug não muda.")

    # Quem não é o autor recebe 403 na tela, no envio e na exclusão.
    for n in [Navegador(porta, LIA) for _, porta in portas]:
        for obtido, caso in [
            (n.pedir("/articles/edit/mapa-da-feira")[0], "tela de edição"),
            (n.enviar({"title": "Tentativa de outro autor"}, caminho="/articles/edit/mapa-da-feira", tela="/articles")[0], "edição"),
            (n.enviar({}, caminho="/articles/delete/mapa-da-feira", tela="/articles")[0], "exclusão"),
        ]:
            if obtido != 403:
                raise SystemExit(f"Porta {n.porta}: {caso} de outro autor recebeu HTTP {obtido}, esperava 403")
    if consultar(portas[0][1], "/articles/mapa-da-feira")["title"] != "Mapa da feira":
        raise SystemExit("O artigo de outro autor mudou")
    print("Go e CakePHP: quem não é o autor recebe 403 ao abrir a edição, ao editar e ao excluir.")

    # Exclusão: cada aplicação apaga um artigo criado pela API da outra.
    navegadores = [Navegador(porta, LIA) for _, porta in portas]
    criados = []
    try:
        for (nome, porta), n, (_, outra) in zip(portas, navegadores, reversed(portas)):
            titulo = f"Para excluir pelo {nome}"
            _, cab = chamar(outra, status=201, corpo=json.dumps({"title": titulo, "user_id": 7}))
            slug = cab["Location"].rsplit("/", 1)[1]
            criados.append(slug)
            status, cabecalhos, _ = n.enviar({}, caminho=f"/articles/delete/{slug}", tela="/articles")
            if status != 302 or urlparse(cabecalhos.get("Location", "")).path != "/articles":
                raise SystemExit(f"{nome}: exclusão recebeu HTTP {status}")
            _, _, corpo = n.pedir("/articles")
            if f"O artigo {titulo} foi excluído." not in corpo:
                raise SystemExit(f"{nome}: faltou o Flash da exclusão")
            for _, p in portas:
                consultar(p, f"/articles/{slug}", 404)
        for n in navegadores:
            casos = [
                (n.pedir("/articles/delete/primeira-pauta")[0], 405, "GET na exclusão"),
                (n.enviar({}, caminho="/articles/delete/nao-existe", tela="/articles")[0], 404, "exclusão de artigo inexistente"),
                (n.enviar({}, caminho="/articles/delete/primeira-pauta", tela="/articles", site="cross-site")[0], 403, "exclusão vinda de outro site"),
                (n.pedir("/articles/edit/nao-existe")[0], 404, "edição de artigo inexistente"),
            ]
            for obtido, esperado, caso in casos:
                if obtido != esperado:
                    raise SystemExit(f"Porta {n.porta}: {caso} recebeu HTTP {obtido}, esperava {esperado}")
    finally:
        if criados:
            excluir_artigos_teste("slug IN (" + ", ".join(f"N'{s}'" for s in criados) + ")")
    consultar(portas[0][1], "/articles/primeira-pauta")
    print("Go e CakePHP: exclusão com Flash; 405 em GET, 404 para slug inexistente e 403 vindo de outro site.")


def mesmo_json(a, b):
    return json.dumps(a, sort_keys=True) == json.dumps(b, sort_keys=True)


SERVIDOR = "sqlserver"  # trocado por --banco


def sqlcmd_sa(sql, leitura=False):
    """Executa SQL como administrador dentro do contêiner do laboratório (sa ou root)."""
    if SERVIDOR == "mysql":
        comando = 'export MYSQL_PWD=$MYSQL_ROOT_PASSWORD; exec mysql -uroot -h127.0.0.1 --default-character-set=utf8mb4 -N -B "$1"'
        conteiner = "vereda-mysql-1"
    else:
        comando = 'export SQLCMDPASSWORD=$MSSQL_SA_PASSWORD; exec /opt/mssql-tools18/bin/sqlcmd -U sa -S localhost -C -b -h -1 -W -s "|" -d "$1"'
        conteiner = "vereda-sqlserver-1"
        sql = "SET NOCOUNT ON;\n" + sql
    result = subprocess.run(["docker", "exec", "-i", conteiner, "sh", "-c", comando, "sh", args.base_teste],
                            input=sql.encode("utf-8"), check=True,
                            stdout=subprocess.PIPE if leitura else subprocess.DEVNULL)
    if leitura:
        return [linha.strip() for linha in result.stdout.decode("utf-8").splitlines() if linha.strip()]


def excluir_artigos_teste(filtro):
    """Repara a contagem quando a limpeza da fixture grava diretamente no banco."""
    sqlcmd_sa(
        f"DELETE FROM articles WHERE {filtro};"
        "UPDATE users SET article_count = (SELECT COUNT(*) FROM articles WHERE articles.user_id = users.id);"
    )


def conferir_counter_cache():
    total = sqlcmd_sa(
        "SELECT id FROM users WHERE article_count <> "
        "(SELECT COUNT(*) FROM articles WHERE articles.user_id = users.id);",
        leitura=True,
    )
    if total:
        raise SystemExit(f"CounterCache: contagem divergente para usuários {total}")


def conferir_base_teste(portas):
    """Confirma que ambas as aplicações leem a base de teste antes de escrever via HTTP."""
    marca = f"vereda-prova-{uuid4().hex}"
    sqlcmd_sa(f"INSERT INTO tags (title) VALUES ('{marca}');")
    try:
        for nome, porta in portas:
            status, _, corpo = Navegador(porta).pedir("/tags")
            if status != 200 or not any(len(linha) > 1 and linha[1] == marca for linha in linhas(corpo)[1]):
                raise SystemExit(f"{nome} na porta {porta} não está lendo a base {args.base_teste}.")
    finally:
        sqlcmd_sa(f"DELETE FROM tags WHERE title = '{marca}';")
    print(f"Go e CakePHP: conexão com a base de teste {args.base_teste} confirmada.")


def comparar_timestamp(portas):
    """Compara Timestamp, CounterCache e rollback na mesma gravação."""
    marca = uuid4().hex[:12]
    bloqueada = f"timestamp-bloqueada-{marca}"
    restricao = f"ck_timestamp_{marca}"
    artigos = []
    com_restricao = False

    def agora_utc():
        return datetime.now(timezone.utc).replace(tzinfo=None, microsecond=0)

    def datas(slug):
        linhas = sqlcmd_sa(f"SELECT created, modified FROM articles WHERE slug = '{slug}';", leitura=True)
        if len(linhas) != 1:
            raise SystemExit(f"Timestamp: esperava um artigo com slug {slug}")
        try:
            return tuple(datetime.fromisoformat(campo.strip()) for campo in re.split(r"[|\t]", linhas[0]))
        except ValueError as err:
            raise SystemExit(f"Timestamp: datas inválidas em {slug}: {linhas[0]}") from err

    conferir_counter_cache()
    try:
        sqlcmd_sa(f"INSERT INTO tags (title) VALUES ('{bloqueada}');")
        tag_id = int(sqlcmd_sa(f"SELECT id FROM tags WHERE title = '{bloqueada}';", leitura=True)[0])
        sqlcmd_sa(f"ALTER TABLE articles_tags ADD CONSTRAINT {restricao} CHECK (tag_id <> {tag_id});")
        com_restricao = True

        for nome, porta in portas:
            navegador = sessao(porta)
            titulo = f"Timestamp {marca} {nome}"
            slug = f"timestamp-{marca}-{nome.lower()}"
            falho = slug + "-falha"
            artigos.extend((slug, falho))
            inicio = agora_utc()
            chamar(porta, status=201, corpo=json.dumps({
                "title": titulo, "created": "1990-01-01", "modified": "1990-01-01",
            }))
            created, modified = datas(slug)
            if created != modified or not inicio <= created <= agora_utc():
                raise SystemExit(f"{nome}: as datas de criação não vieram do relógio da Table")
            conferir_counter_cache()

            editar = f"/articles/edit/{slug}"
            sleep(1.1)
            titulo_editado = titulo + " editado"
            status, _, _ = navegador.enviar({"title": titulo_editado, "tag_string": "go"}, caminho=editar)
            alterado = datas(slug)
            if status != 302 or alterado[0] != created or alterado[1] <= modified:
                raise SystemExit(f"{nome}: edição não preservou created e avançou modified")

            sleep(1.1)
            status, _, _ = navegador.enviar({"title": titulo_editado}, caminho=editar)
            if status != 302 or datas(slug) != alterado:
                raise SystemExit(f"{nome}: edição sem alterações mudou as datas")
            status, _, _ = navegador.enviar({"tag_string": "cakephp"}, caminho=editar)
            antes = datas(slug)
            if status != 302 or antes[0] != created or antes[1] <= alterado[1]:
                raise SystemExit(f"{nome}: edição só das tags não avançou modified")

            detalhe = consultar(porta, f"/articles/{slug}")
            sleep(1.1)
            status, _, _ = navegador.enviar(
                {"title": titulo + " revertido", "tag_string": bloqueada}, caminho=editar)
            if status != 500 or datas(slug) != antes or consultar(porta, f"/articles/{slug}") != detalhe:
                raise SystemExit(f"{nome}: rollback não preservou título, vínculos e datas")

            status, _, _ = navegador.enviar({"title": titulo + " falha", "tag_string": bloqueada})
            if status != 500 or sqlcmd_sa(f"SELECT id FROM articles WHERE slug = '{falho}';", leitura=True):
                raise SystemExit(f"{nome}: criação com vínculo inválido escapou do rollback")
            conferir_counter_cache()

            status, _, _ = navegador.enviar({}, caminho=f"/articles/delete/{slug}", tela="/articles")
            if status != 302 or sqlcmd_sa(f"SELECT id FROM articles WHERE slug = '{slug}';", leitura=True):
                raise SystemExit(f"{nome}: artigo permaneceu no banco após excluir")
            conferir_counter_cache()

        print("Go e CakePHP: Timestamp, CounterCache e rollback conferidos na gravação e na exclusão.")
    finally:
        if com_restricao:
            operacao = "DROP CHECK" if SERVIDOR == "mysql" else "DROP CONSTRAINT"
            sqlcmd_sa(f"ALTER TABLE articles_tags {operacao} {restricao};")
        if artigos:
            ids = ", ".join(f"'{slug}'" for slug in artigos)
            excluir_artigos_teste(f"slug IN ({ids})")
        sqlcmd_sa(f"DELETE FROM tags WHERE title = '{bloqueada}';")


def comparar_editorial(portas):
    path = "/editorial-notes"
    constraint = "ck_editorial_" + uuid4().hex[:10]
    installed = False

    def request(porta, route, data=None, status=200, email=LIA):
        req = Request(f"http://127.0.0.1:{porta}{path}{route}",
                      data=None if data is None else json.dumps(data).encode(),
                      headers={"Accept": "application/json", "Content-Type": "application/json"})
        try:
            res = sessao(porta, email).abrir(req, timeout=15)
        except HTTPError as error:
            res = error
        with res:
            assert res.status == status, (porta, route, res.status, status, res.read()[:500])
            return json.load(res) if status < 500 else None

    def rows(sql):
        return sqlcmd_sa(sql, leitura=True)

    def counters(lia, rui):
        raw = rows("SELECT editorial_total, editorial_open, editorial_priority FROM users WHERE id IN (7, 9) ORDER BY id;")
        actual = [tuple(map(int, re.split(r"[|\t]", row))) for row in raw]
        assert actual == [lia, rui], actual

    def database_state():
        return rows("SELECT id, user_id, subject, state, priority, recorded_at, revised_at, reviewed_at FROM editorial_notes ORDER BY id;") + rows(
            "SELECT id, editorial_total, editorial_open, editorial_priority FROM users ORDER BY id;")

    if rows("SELECT COUNT(*) FROM editorial_notes;") != ["0"]:
        raise SystemExit("Use uma base de teste nova, com notas editoriais vazias.")
    empty = (0, 0, 0)
    counters(empty, empty)
    try:
        for _, porta in portas:
            original = {"subject": "Revisar índice", "state": "open", "priority": True}
            a = request(porta, "", original)
            assert a["user_id"] == 7 and a["recorded_at"] == a["revised_at"] and a["reviewed_at"] is None
            assert datetime.fromisoformat(a["recorded_at"]).tzinfo is not None
            counters((1, 1, 1), empty)
            closed = request(porta, "", {**original, "subject": "Nota encerrada", "state": "closed"})
            counters((2, 1, 1), empty)
            ident = {"id": a["id"]}
            note_url = f"/{a['id']}"
            assert request(porta, note_url) == a
            sleep(1.1)
            touched = request(porta, "/touch", ident)
            assert touched["reviewed_at"] > a["recorded_at"] and touched == {**a, "reviewed_at": touched["reviewed_at"]}
            counters((2, 1, 1), empty)
            edit = {**ident, **original, "priority": False}
            edited = request(porta, "/edit", edit)
            assert edited["revised_at"] > a["revised_at"] and edited == {**touched, "priority": False, "revised_at": edited["revised_at"]}
            counters((2, 1, 0), empty)
            assert request(porta, "/edit", edit) == edited
            before = database_state()
            sqlcmd_sa(f"ALTER TABLE users ADD CONSTRAINT {constraint} CHECK (id <> 9 OR editorial_priority = 0);")
            installed = True
            sleep(1.1)
            transfer = {**ident, **original, "owner_id": 9, "subject": "Nota transferida"}
            request(porta, "/edit", transfer, 500)
            assert database_state() == before, "Falha no novo contador não reverteu a nota e os contadores"
            assert request(porta, note_url) == edited
            drop = "DROP CHECK" if SERVIDOR == "mysql" else "DROP CONSTRAINT"
            sqlcmd_sa(f"ALTER TABLE users {drop} {constraint};")
            installed = False
            moved = request(porta, "/edit", transfer)
            assert moved["user_id"] == 9 and moved["revised_at"] > edited["revised_at"]
            counters((1, 0, 0), (1, 1, 1))
            request(porta, "/touch", ident, 403)
            assert request(porta, note_url, email=RUI) == moved
            request(porta, "/delete", ident, email=RUI)
            counters((1, 0, 0), empty)
            request(porta, "/delete", {"id": closed["id"]})
            counters(empty, empty)
    finally:
        if installed:
            drop = "DROP CHECK" if SERVIDOR == "mysql" else "DROP CONSTRAINT"
            sqlcmd_sa(f"ALTER TABLE users {drop} {constraint};")
        sqlcmd_sa("DELETE FROM editorial_notes; UPDATE users SET editorial_total = 0, editorial_open = 0, editorial_priority = 0;")
    print("Go e CakePHP: Timestamp configurável, touch, contadores filtrados, transferência e rollback físico conferidos.")


def comparar_eventos(portas):
    marca = uuid4().hex[:10]
    prefix = "eventos-" + marca
    tag = prefix + "-tag"
    constraint = "ck_eventos_" + marca
    has_constraint = False
    base_trace = ["guard", "audit", "Model.beforeRules", "Model.afterRules", "Model.beforeSave"]

    def enviar(porta, title, tag_string="go", stop=False):
        data = json.dumps({"title": title, "tag_string": tag_string, "stop": stop})
        return chamar(porta, "/article-events", corpo=data)[0]

    try:
        sqlcmd_sa(f"INSERT INTO tags (title) VALUES ('{tag}');")
        tag_id = int(sqlcmd_sa(f"SELECT id FROM tags WHERE title = '{tag}';", leitura=True)[0])
        sqlcmd_sa(f"ALTER TABLE articles_tags ADD CONSTRAINT {constraint} CHECK (tag_id <> {tag_id});")
        has_constraint = True
        for name, port in portas:
            assert enviar(port, prefix + "-stop-" + name, stop=True) == {"outcome": "blocked", "trace": ["guard"]}
            assert enviar(port, prefix + "-rollback-" + name, tag) == {"outcome": "rolled_back", "trace": base_trace}
            assert not sqlcmd_sa(f"SELECT id FROM articles WHERE slug LIKE '{prefix}-stop-%' OR slug LIKE '{prefix}-rollback-%';", leitura=True)
            saved = enviar(port, prefix + "-commit-" + name)
            assert saved["outcome"] == "committed" and saved["trace"] == base_trace + [
                "Model.afterSave", "Model.afterSaveCommit", "Model.beforeFind"], saved
            assert consultar(port, "/articles/" + saved["slug"])["tags"][0]["title"] == "go"
            conferir_counter_cache()
    finally:
        if has_constraint:
            drop = "DROP CHECK" if SERVIDOR == "mysql" else "DROP CONSTRAINT"
            sqlcmd_sa(f"ALTER TABLE articles_tags {drop} {constraint};")
        excluir_artigos_teste(f"slug LIKE '{prefix}-%'")
        sqlcmd_sa(f"DELETE FROM tags WHERE title = '{tag}';")
    print("Go e CakePHP: prioridade, remoção, interrupção, consulta e eventos de gravação e commit conferidos.")


OBRIGATORIO = {"_required": "Campo obrigatório"}

# Corpo enviado e resposta 422 esperada. Nenhum destes casos grava no banco.
INVALIDOS = [
    ("sem campos", {}, {"title": OBRIGATORIO}),
    ("título vazio", {"title": ""}, {"title": {"_empty": "Informe o título"}}),
    ("título curto", {"title": "Nota", "user_id": 9},
     {"title": {"minLength": "O título precisa de pelo menos 10 caracteres"}}),
    ("título longo", {"title": "á" * 201},
     {"title": {"maxLength": "O título pode ter no máximo 200 caracteres"}}),
    ("tipo errado", {"title": ["x"]}, {"title": {"scalar": "Informe um texto"}}),
    ("slug repetido", {"title": "Mapa da Feira!"},
     {"slug": {"_isUnique": "Já existe um artigo com este slug"}}),
]


# Tags de cada artigo fictício (examples/cms/data/*/003_tags.sql), em ordem de título.
TAGS_FIXTURE = {
    "primeira-pauta": [{"id": 1, "title": "cakephp"}, {"id": 2, "title": "go"}],
    "mapa-da-feira": [{"id": 3, "title": "feira"}],
    "notas-de-campo": [],
}

RESTAURA_TAGS = """
DELETE FROM articles_tags WHERE article_id IN (10, 20, 30);
INSERT INTO articles_tags (article_id, tag_id) VALUES (10, 1), (10, 2), (20, 3);
DELETE FROM tags WHERE id NOT IN (1, 2, 3);
"""


def comparar_tags(portas):
    """Listas por tag, tags na criação pela API e na edição pelo formulário, alternando as aplicações."""
    caminhos = ["/articles/tagged/go", "/articles/tagged/feira/go", "/articles/tagged/inexistente",
                "/articles/tagged", "/articles/tagged/cakephp"]
    for caminho in caminhos:
        respostas = [consultar(porta, caminho) for _, porta in portas]
        if respostas[0] != respostas[1]:
            raise SystemExit(f"Lista por tag divergente em {caminho}:" + chr(10) + f"Go {respostas[0]!r}" + chr(10) + f"CakePHP {respostas[1]!r}")
    comparar_html(portas, [(c, NAVEGADOR, 200) for c in caminhos] + [("/articles/primeira-pauta", NAVEGADOR, 200)])
    # O formulário se compara pelo conteúdo: o FormHelper acrescenta atributos de validação do navegador.
    telas = [Navegador(porta, LIA).formulario("/articles/edit/primeira-pauta")[0] for _, porta in portas]
    if telas[0] != telas[1] or ("input", "tag_string", "text", "cakephp, go", False) not in telas[0]:
        raise SystemExit(f"Formulário com tags divergente: {telas!r}")

    criados = []
    try:
        # O Go cria pela API com tags novas e repetidas; o Cake lê igual.
        corpo = json.dumps({"title": "Ideias para a feira", "user_id": 7, "tag_string": "Go, novas ideias, go, , feira"})
        artigo, cab = chamar(portas[0][1], status=201, corpo=corpo)
        slug = cab["Location"].rsplit("/", 1)[1]
        criados.append(slug)
        titulos = [t["title"] for t in artigo["tags"]]
        if titulos != ["feira", "go", "novas ideias"] or consultar(portas[1][1], f"/articles/{slug}") != artigo:
            raise SystemExit(f"Tags da criação divergentes: {artigo!r}")

        # O Cake edita as tags pelo formulário, inclusive reaproveitando "novas ideias"; o Go lê igual.
        cake = Navegador(portas[1][1], LIA)
        for tag_string, esperado in [("Novas ideias, cakephp", ["cakephp", "novas ideias"]), ("", [])]:
            status, _, _ = cake.enviar({"tag_string": tag_string}, caminho=f"/articles/edit/{slug}")
            lidos = [consultar(porta, f"/articles/{slug}") for _, porta in portas]
            if status != 302 or lidos[0] != lidos[1] or [t["title"] for t in lidos[0]["tags"]] != esperado:
                raise SystemExit(f"Edição de tags '{tag_string}': HTTP {status}, {lidos!r}")
    finally:
        if criados:
            excluir_artigos_teste("slug IN (" + ", ".join(f"N'{s}'" for s in criados) + ")")
            sqlcmd_sa(RESTAURA_TAGS)
    print(f"Go e CakePHP: {len(caminhos)} listas por tag iguais em JSON e HTML; tags criadas e editadas por um aparecem iguais no outro.")


class Linhas(HTMLParser):
    """Texto das células de cada linha do <tbody> (ou das tabelas sem tbody) e o <h3>."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.linhas, self.titulo = [], None
        self._linha = self._celula = self._h3 = None

    def handle_starttag(self, tag, attrs):
        if tag == "tr":
            self._linha = []
        elif tag in ("td", "th") and self._linha is not None:
            self._celula = ""
        elif tag == "h3":
            self._h3 = ""

    def handle_data(self, data):
        if self._celula is not None:
            self._celula += data
        if self._h3 is not None:
            self._h3 += data

    def handle_endtag(self, tag):
        if tag in ("td", "th") and self._celula is not None:
            self._linha.append(" ".join(self._celula.split()))
            self._celula = None
        elif tag == "tr" and self._linha is not None:
            self.linhas.append(tuple(self._linha))
            self._linha = None
        elif tag == "h3" and self._h3 is not None:
            self.titulo = " ".join(self._h3.split())
            self._h3 = None


def linhas(corpo):
    p = Linhas()
    p.feed(corpo)
    return p.titulo, p.linhas


def flashes(corpo):
    return re.findall(r'<div class="message (success|error)"[^>]*>([^<]*)</div>', corpo)


def comparar_bake(portas):
    """CRUD de Tags gerado pelo Bake do Cake e pelo bake do Vereda, pelo navegador."""
    navegadores = [Navegador(porta, LIA) for _, porta in portas]

    def iguais(caso, respostas, extrair):
        a, b = (extrair(r) for r in respostas)
        if a != b:
            raise SystemExit(f"Bake divergente em {caso}:" + chr(10) + f"Go {a!r}" + chr(10) + f"CakePHP {b!r}")
        return a

    # O index do Bake pagina sem ORDER BY, e a ordem fica a cargo do banco (no SQL Server, a do
    # índice único de title). O bake do Vereda ordena por id. As linhas são comparadas sem ordem.
    iguais("índice", [n.pedir("/tags") for n in navegadores],
           lambda r: (r[0], linhas(r[2])[0], sorted(linhas(r[2])[1])))
    iguais("formulário vazio", [n.formulario("/tags/add")[0] for n in navegadores], lambda x: x)
    for caso, campos in [("título vazio", {"title": ""}), ("título repetido", {"title": "go"}),
                         ("título longo", {"title": "x" * 192}), ("sem campos", {})]:
        iguais(caso, [n.enviar(campos, caminho="/tags/add") for n in navegadores],
               lambda r: (r[0], itens(r[2])))
    print("Go e CakePHP: índice, formulário e 4 envios inválidos do CRUD de Tags iguais (campos, erros e Flash).")

    criados = []
    try:
        for (nome, _), n, (_, outra), titulo in zip(portas, navegadores, reversed(portas), ["tag-do-go", "tag-do-cake"]):
            status, cab, _ = n.enviar({"title": titulo, "articles[_ids]": "", "articles[_ids][]": ["10", "20"]}, caminho="/tags/add")
            criados.append(titulo)
            if status != 302 or urlparse(cab.get("Location", "")).path != "/tags":
                raise SystemExit(f"{nome}: criação de tag recebeu HTTP {status}")
            _, _, corpo = n.pedir("/tags")
            if ("success", "Registro salvo.") not in flashes(corpo):
                raise SystemExit(f"{nome}: faltou o Flash da criação")
            novo = [l for l in linhas(corpo)[1] if len(l) > 1 and l[1] == titulo]
            if not novo:
                raise SystemExit(f"{nome}: a tag criada não aparece no índice")
            tag_id = novo[0][0]
            # A outra aplicação mostra a tag criada com os artigos ligados.
            iguais(f"visualização da tag criada pelo {nome}", [m.pedir(f"/tags/view/{tag_id}") for m in navegadores],
                   lambda r: (r[0], linhas(r[2])))
            vista = linhas(navegadores[1].pedir(f"/tags/view/{tag_id}")[2])
            if vista[0] != titulo or not any("Primeira pauta" in l for l in vista[1]):
                raise SystemExit(f"Visualização sem o título ou os artigos: {vista!r}")
            # A outra aplicação edita: troca o título e deixa só um artigo.
            outro = next(m for m in navegadores if m.porta == outra)
            iguais(f"edição da tag criada pelo {nome}", [m.formulario(f"/tags/edit/{tag_id}")[0] for m in navegadores], lambda x: x)
            status, _, _ = outro.enviar({"title": titulo + "-editada", "articles[_ids]": "", "articles[_ids][]": ["30"]},
                                        caminho=f"/tags/edit/{tag_id}")
            criados.append(titulo + "-editada")
            vista = linhas(n.pedir(f"/tags/view/{tag_id}")[2])
            if status != 302 or vista[0] != titulo + "-editada" or not any("Notas de campo" in l for l in vista[1])                     or any("Primeira pauta" in l for l in vista[1]):
                raise SystemExit(f"Edição cruzada: HTTP {status}, {vista!r}")
            # E exclui.
            status, _, _ = outro.enviar({}, caminho=f"/tags/delete/{tag_id}", tela="/tags")
            _, _, corpo = outro.pedir("/tags")
            if status != 302 or ("success", "Registro excluído.") not in flashes(corpo):
                raise SystemExit(f"Exclusão da tag {tag_id}: HTTP {status}")
            for m in navegadores:
                if m.pedir(f"/tags/view/{tag_id}")[0] != 404:
                    raise SystemExit(f"Porta {m.porta}: a tag excluída ainda abre")
        for caminho in ["/tags/view/999999", "/tags/edit/999999"]:
            iguais(caminho, [n.pedir(caminho) for n in navegadores], lambda r: r[0])
    finally:
        if criados:
            sqlcmd_sa("DELETE FROM tags WHERE title IN (" + ", ".join(f"N'{t}'" for t in criados) + ");" + RESTAURA_TAGS)
    print("Go e CakePHP: tag criada por um é vista, editada e excluída pelo outro; 404 para id inexistente.")


def caminho_de(cabecalhos):
    u = urlparse(cabecalhos.get("Location", ""))
    return u.path + ("?" + u.query if u.query else "")


def comparar_translate(portas):
    leitura = "/article-translations/primeira-pauta"
    escrita = "/article-translations"
    artigo = {"slug": "primeira-pauta"}
    if sqlcmd_sa("SELECT COUNT(*) FROM articles_translations WHERE id = 10;", leitura=True) != ["0"]:
        raise SystemExit("Translate: prepare uma base de teste nova, com traduções vazias.")

    def snapshot():
        return sqlcmd_sa("SELECT locale, title FROM articles_translations WHERE id = 10 ORDER BY locale;", leitura=True)

    for nome, porta in portas:
        check_name = "ck_translate_" + uuid4().hex[:10]
        constraint = False
        navegador = sessao(porta)

        def gravar(en=None, es=None, status=200):
            translations = {
                lang: {"title": title}
                for lang, title in (("en", en), ("es", es)) if title is not None
            }
            data = json.dumps({**artigo, "translations": translations}).encode()
            pedido = Request(f"http://127.0.0.1:{porta}{escrita}", data=data,
                             headers={"Accept": "application/json", "Content-Type": "application/json"})
            try:
                resposta = navegador.abrir(pedido, timeout=15)
            except HTTPError as error:
                resposta = error
            with resposta:
                if resposta.status != status or (status == 200 and json.load(resposta) != {"id": 10}):
                    raise SystemExit(f"{nome}: escrita de tradução voltou HTTP {resposta.status}, esperava {status}.")

        def conferir(query, title, translations):
            esperado = {"id": 10, "title": title, "translations": {lang: {"title": text} for lang, text in translations.items()}}
            recebido = consultar(porta, leitura + query)
            if recebido != esperado:
                raise SystemExit(f"{nome}: leitura de tradução divergente: {recebido!r}, esperava {esperado!r}")

        try:
            conferir("?locale=fr", "Primeira pauta", {})
            en = "The first newsroom assignment"
            es = "La primera tarea del diario"
            gravar(en, es)
            conferir("?locale=fr&include=es", en, {"es": es})
            conferir("?locale=es&include=en,es", es, {"en": en, "es": es})
            conferir("?locale=pt", "Primeira pauta", {})
            es = "La primera tarea revisada"
            gravar(es=es)
            conferir("?locale=es&include=en,es", es, {"en": en, "es": es})
            before = snapshot()
            sqlcmd_sa(f"ALTER TABLE articles_translations ADD CONSTRAINT {check_name} CHECK (title <> 'blocked translation');")
            constraint = True
            gravar("English text to be rolled back", "blocked translation", status=500)
            if before != snapshot():
                raise SystemExit(f"{nome}: a falha na segunda tradução não reverteu a primeira.")
            conferir("?locale=en&include=en,es", en, {"en": en, "es": es})
            if consultar(porta, "/articles/primeira-pauta")["title"] != "Primeira pauta":
                raise SystemExit(f"{nome}: editar a tradução alterou o original.")
        finally:
            if constraint:
                drop = "DROP CHECK" if SERVIDOR == "mysql" else "DROP CONSTRAINT"
                sqlcmd_sa(f"ALTER TABLE articles_translations {drop} {check_name};")
            sqlcmd_sa("DELETE FROM articles_translations WHERE id = 10;")
    print("Go e CakePHP: idiomas selecionados, fallback, edição isolada e rollback de traduções conferidos.")


def comparar_recursos(portas, vazia):
    for nome, porta in portas:
        base = "/api/articles"
        lista, cabecalhos = chamar(porta, base)
        links = ", ".join(cabecalhos.get_all("Link", []))
        esperados = '</api/articles>; rel="self"'
        if not vazia:
            esperados += ', </api/articles/10>; rel="item"'
        if lista != consultar(porta) or links != esperados:
            raise SystemExit(f"{nome}: índice ou links REST divergentes: {links}")
        if vazia:
            continue
        destino = re.search(r'<([^>]+)>; rel="item"', links).group(1)
        if consultar(porta, destino) != consultar(porta, "/articles/primeira-pauta"):
            raise SystemExit(f"{nome}: o link por nome não resolveu o detalhe REST.")
        if consultar(porta, f"{base}/10/tags/2") != {"id": 2, "title": "go"}:
            raise SystemExit(f"{nome}: o recurso aninhado perdeu os identificadores.")
        if consultar(porta, f"{base}/20/tags/2", 404) != {"error": "Recurso não encontrado"}:
            raise SystemExit(f"{nome}: buscou a tag em outro artigo.")
        for path, method, expected in ((f"{base}/10", "OPTIONS", 405), (f"{base}/10/tags", "GET", 404)):
            req = Request(f"http://127.0.0.1:{porta}{path}", method=method)
            try:
                response = urlopen(req, timeout=15)
            except HTTPError as error:
                response = error
            with response:
                if response.status != expected:
                    raise SystemExit(f"{nome}: {method} {path} devolveu {response.status}, esperava {expected}.")
    print("Go e CakePHP: rotas REST por nome, recurso aninhado e ações indisponíveis conferidos.")


def comparar_tree(portas):
    base = "/categories"
    if sqlcmd_sa("SELECT COUNT(*) FROM categories;", leitura=True) != ["0"]:
        raise SystemExit("Tree: prepare uma base de teste nova, com categorias vazias.")

    def snapshot():
        return sqlcmd_sa("SELECT id, parent_id, lft, rght FROM categories ORDER BY id;", leitura=True)

    for nome, porta in portas:
        ids = {}
        check_name = "ck_tree_" + uuid4().hex[:12]
        constraint = False
        navegador = sessao(porta)

        def post(path, expected, data):
            req = Request(f"http://127.0.0.1:{porta}{path}", data=json.dumps(data).encode(),
                          headers={"Accept": "application/json", "Content-Type": "application/json"})
            try:
                response = navegador.abrir(req, timeout=15)
            except HTTPError as error:
                response = error
            with response:
                if response.status != expected:
                    raise SystemExit(f"{nome}: Tree {path}: HTTP {response.status}, esperado {expected}.")
                return json.load(response) if expected != 500 else None

        def ordered(path, *names):
            actual = consultar(porta, path)
            if [node["name"] for node in actual] != list(names):
                raise SystemExit(f"{nome}: Tree {path} devolveu ordem inesperada: {actual!r}")
            if any(node["id"] != ids[node["name"]] for node in actual):
                raise SystemExit(f"{nome}: Tree {path} mudou IDs durante a movimentação.")

        try:
            for label, parent in (("Raiz A", None), ("Raiz B", None), ("Ramo", "Raiz A"), ("Neto", "Ramo"), ("Irmao", "Raiz B")):
                created = post(base, 201, {"name": label, "parent_id": ids.get(parent)})
                ids[label] = created["id"]
                if created != {"id": ids[label], "parent_id": ids.get(parent), "name": label}:
                    raise SystemExit(f"{nome}: categoria criada divergiu: {created!r}")
            ramo, neto, raiz_b = ids["Ramo"], ids["Neto"], ids["Raiz B"]
            ordered(base, "Raiz A", "Ramo", "Neto", "Raiz B", "Irmao")
            ordered(f"{base}/{neto}/path", "Raiz A", "Ramo", "Neto")
            ordered(f"{base}/{ramo}/descendants", "Neto")
            ordered(f"{base}/{neto}/descendants")
            post(base + "/move", 200, {"id": ramo, "parent_id": raiz_b})
            ordered(base, "Raiz A", "Raiz B", "Irmao", "Ramo", "Neto")
            ordered(f"{base}/{neto}/path", "Raiz B", "Ramo", "Neto")
            before = snapshot()
            for bad, message in ((neto, "A mudança criaria um ciclo"), (2147483647, "Pai inexistente")):
                want = {"errors": {"parent_id": {"tree": message}}}
                if post(base + "/move", 422, {"id": ramo, "parent_id": bad}) != want or snapshot() != before:
                    raise SystemExit(f"{nome}: rejeição de ciclo ou pai inexistente mudou a árvore.")
            lft = int(sqlcmd_sa(f"SELECT lft FROM categories WHERE id = {neto};", leitura=True)[0])
            sqlcmd_sa(f"ALTER TABLE categories ADD CONSTRAINT {check_name} CHECK (name <> 'Neto' OR lft = {lft});")
            constraint = True
            post(base + "/move", 500, {"id": ramo, "parent_id": ids["Raiz A"]})
            if snapshot() != before:
                raise SystemExit(f"{nome}: falha de persistência alterou a árvore.")
            drop = "DROP CHECK" if SERVIDOR == "mysql" else "DROP CONSTRAINT"
            sqlcmd_sa(f"ALTER TABLE categories {drop} {check_name};")
            constraint = False
            post(base + "/move", 200, {"id": ramo, "parent_id": None})
            ordered(f"{base}/{neto}/path", "Ramo", "Neto")
        finally:
            if constraint:
                drop = "DROP CHECK" if SERVIDOR == "mysql" else "DROP CONSTRAINT"
                sqlcmd_sa(f"ALTER TABLE categories {drop} {check_name};")
            for label in ("Neto", "Irmao", "Ramo", "Raiz A", "Raiz B"):
                if label in ids:
                    sqlcmd_sa(f"DELETE FROM categories WHERE id = {ids[label]};")
    print("Go e CakePHP: Tree comparado na criação, leitura, mudança de ramo, ciclo e rollback.")


def comparar_tree_avancado(portas):
    principal, arquivo = "/categories", "/archive/categories"
    if sqlcmd_sa("SELECT COUNT(*) FROM categories;", leitura=True) != ["0"]:
        raise SystemExit("Tree avançado: prepare uma base de teste nova, com categorias vazias.")

    def post(porta, path, payload, status=200):
        return chamar(porta, path, status, json.dumps(payload))

    def nomes(porta, path):
        rows = consultar(porta, path)
        assert len({row["id"] for row in rows}) == len(rows), (porta, path, rows)
        return [row["name"] for row in rows]

    def snapshot(scope):
        return sqlcmd_sa(f"SELECT id, parent_id, lft, rght FROM categories WHERE tree_key = '{scope}' ORDER BY id;", leitura=True)

    for _, porta in portas:
        ids = {}

        def criar(path, nome, parent=None):
            row, headers = post(porta, path, {"name": nome, "parent_id": parent}, 201)
            id_node = row["id"]
            assert isinstance(id_node, int) and id_node > 0
            ids[nome] = id_node
            assert headers["Location"] == f"{path}/{id_node}/path"
            return id_node

        try:
            aroot = criar(arquivo, "Arquivo")
            criar(arquivo, "Arquivado", aroot)
            archived_state = snapshot("archive")
            root = criar(principal, "Raiz")
            a = criar(principal, "A", root)
            promoted = criar(principal, "A1", a)
            b = criar(principal, "B", root)
            c = criar(principal, "C", root)
            c1 = criar(principal, "C1", c)
            criar(principal, "C2", c1)
            assert consultar(porta, f"{arquivo}/{a}/path", 404) == {"error": "Recurso não encontrado"}
            assert post(porta, principal + "/move", {"id": a, "parent_id": aroot}, 422)[0] == {
                "errors": {"parent_id": {"tree": "Pai inexistente"}}}
            post(porta, principal + "/reorder", {"id": c, "steps": -100})
            assert nomes(porta, principal) == ["Raiz", "C", "C1", "C2", "A", "A1", "B"]
            post(porta, principal + "/reorder", {"id": c, "steps": 1})
            assert nomes(porta, principal) == ["Raiz", "A", "A1", "C", "C1", "C2", "B"]
            post(porta, principal + "/remove", {"id": a})
            assert nomes(porta, f"{principal}/{promoted}/path") == ["Raiz", "A1"]
            assert nomes(porta, principal) == ["Raiz", "A1", "C", "C1", "C2", "B"]
            post(porta, principal + "/remove", {"id": c, "branch": True})
            assert nomes(porta, principal) == ["Raiz", "A1", "B"]
            assert consultar(porta, f"{principal}/{ids['C2']}/path", 404)
            d = criar(principal, "D", root)
            post(porta, principal + "/reorder", {"id": d, "steps": -2})

            sqlcmd_sa(f"UPDATE categories SET parent_id = {aroot} WHERE id = {promoted};")
            invalid_state = snapshot("main")
            assert consultar(porta, principal + "/verify") == {"valid": False}
            assert consultar(porta, arquivo + "/verify") == {"valid": True}
            post(porta, principal + "/recover", {}, 409)
            assert snapshot("main") == invalid_state
            sqlcmd_sa(f"UPDATE categories SET parent_id = {root}, lft = lft + 200 WHERE id = {promoted};")
            assert consultar(porta, principal + "/verify") == {"valid": False}
            assert post(porta, principal + "/recover", {})[0] == {"valid": True}
            assert nomes(porta, principal) == ["Raiz", "A1", "B", "D"]
            assert consultar(porta, principal + "/verify") == {"valid": True}
            assert snapshot("archive") == archived_state

            before = snapshot("main")
            post(porta, arquivo + "/reorder", {"id": aroot, "steps": 1})
            post(porta, arquivo + "/recover", {})
            assert snapshot("main") == before

            barrier = Barrier(2, timeout=10)

            def reorder_concorrente(target_port, node, steps):
                barrier.wait()
                return post(target_port, principal + "/reorder", {"id": node, "steps": steps})[0]

            with ThreadPoolExecutor(max_workers=2) as workers:
                results = [workers.submit(reorder_concorrente, portas[0][1], promoted, 1),
                           workers.submit(reorder_concorrente, portas[1][1], d, -1)]
                assert [result.result() for result in results] == [{"id": promoted}, {"id": d}]
            after = nomes(porta, principal)
            assert after in [["Raiz", "B", "D", "A1"], ["Raiz", "D", "A1", "B"]], after
            for _, other in portas:
                assert consultar(other, principal + "/verify") == {"valid": True}
                assert nomes(other, principal) == after
            assert snapshot("archive") == archived_state
        finally:
            for id_node in reversed(list(ids.values())):
                sqlcmd_sa(f"DELETE FROM categories WHERE id = {id_node};")
    print("Go e CakePHP: Tree avançado conferido com escopos, reordenação, remoção, recuperação e concorrência.")


def comparar_rotas(portas):
    """Compara o escopo /admin/articles e verifica os links gerados por nome."""
    base = "/admin/articles"
    slug = "primeira-pauta"

    def links(corpo):
        parser = Tokens()
        parser.feed(corpo)
        return [dict(token[2]).get("href") for token in parser.saida if token[:2] == ("abre", "a")]

    def resposta_json(navegador, caminho):
        status, cabecalhos, corpo = navegador.pedir(caminho, accept="application/json")
        if status != 200 or cabecalhos.get_content_type() != "application/json":
            raise SystemExit(f"Porta {navegador.porta}, {caminho}: esperado HTTP 200 JSON, recebido {status} {corpo[:200]!r}")
        return json.loads(corpo)

    for nome, porta in portas:
        anonimo = Navegador(porta)
        for caminho in ("/admin", base, f"{base}/{slug}"):
            status, cabecalhos, _ = anonimo.pedir(caminho)
            if status != 302 or caminho_de(cabecalhos) != f"/users/login?redirect={quote(caminho, safe='')}":
                raise SystemExit(f"{nome}: a rota {caminho} não exigiu login com retorno ao escopo")
        publicar = consultar(porta)["articles"]
        if len(publicar) != 3:
            raise SystemExit(f"{nome}: a listagem pública foi afetada pelo escopo")

        for email, ids in ((LIA, [10, 30]), (RUI, [20])):
            leitor = Navegador(porta, email)
            status, cabecalhos, _ = leitor.pedir("/admin")
            if status != 302 or caminho_de(cabecalhos) != base:
                raise SystemExit(f"{nome}: /admin não levou ao índice nomeado")
            esperado = {"articles": [artigo for artigo in publicar if artigo["id"] in ids]}
            if resposta_json(leitor, base) != esperado:
                raise SystemExit(f"{nome}: a lista administrativa divergiu para {email}")

        lia = Navegador(porta, LIA)
        status, _, corpo = lia.pedir("/articles")
        if status != 200 or base not in links(corpo):
            raise SystemExit(f"{nome}: o índice público não deu acesso ao painel")
        status, _, corpo = lia.pedir(base)
        links_admin = [href for href in links(corpo) if href and href.startswith(base + "/")]
        if status != 200 or links_admin != [f"{base}/{slug}", f"{base}/notas-de-campo"]:
            raise SystemExit(f"{nome}: HTTP {status}, links do escopo incorretos: {links_admin!r}")
        alvo = links_admin[0]
        status, _, corpo = lia.pedir(alvo)
        if status != 200 or base not in links(corpo) or resposta_json(lia, alvo) != consultar(porta, f"/articles/{slug}"):
            raise SystemExit(f"{nome}: o link gerado não chegou à action administrativa")
        for caminho, status in ((f"{base}/mapa-da-feira", 403), (f"{base}/inexistente", 404)):
            if lia.pedir(caminho)[0] != status:
                raise SystemExit(f"{nome}: HTTP {status} esperado em {caminho}")
    print("Go e CakePHP: prefixo /admin, escopo /articles, links nomeados, login e autoria conferidos.")


def comparar_auth(portas):
    """Login, logout e redirecionamentos do plugin Authentication e do web.Auth."""
    anonimos = [Navegador(porta) for _, porta in portas]
    for metodo, caminho, esperado in [
        ("GET", "/articles/add", "/users/login?redirect=%2Farticles%2Fadd"),
        ("GET", "/articles/edit/primeira-pauta", "/users/login?redirect=%2Farticles%2Fedit%2Fprimeira-pauta"),
        ("GET", "/tags/add", "/users/login?redirect=%2Ftags%2Fadd"),
    ]:
        for n in anonimos:
            status, cab, _ = n.pedir(caminho)
            if status != 302 or caminho_de(cab) != esperado:
                raise SystemExit(f"Porta {n.porta}: {caminho} sem login deu HTTP {status} {cab.get('Location')!r}")
    # A API sem sessão também vai para o login; num POST, sem ?redirect=, como no Cake.
    for _, porta in portas:
        pedido = Request(f"http://127.0.0.1:{porta}/articles", data=b'{"title": "Sem login aqui"}', method="POST")
        pedido.add_header("Content-Type", "application/json")
        pedido.add_header("Accept", "application/json")
        try:
            resposta = build_opener(SemRedirect).open(pedido, timeout=15)
        except HTTPError as erro:
            resposta = erro
        if resposta.status != 302 or caminho_de(resposta.headers) != "/users/login":
            raise SystemExit(f"Porta {porta}: POST /articles sem login deu HTTP {resposta.status}")

    telas = [n.formulario("/users/login?redirect=%2Farticles%2Fadd")[0] for n in anonimos]
    if telas[0] != telas[1]:
        raise SystemExit(f"Tela de login divergente:" + chr(10) + f"Go {telas[0]!r}" + chr(10) + f"CakePHP {telas[1]!r}")
    erradas = [n.enviar({"email": LIA, "password": "errada"}, caminho="/users/login") for n in anonimos]
    a, b = (itens(r[2]) for r in erradas)
    if [r[0] for r in erradas] != [200, 200] or a != b or ("texto", "message error", None, "E-mail ou senha inválidos.") not in a:
        raise SystemExit(f"Login inválido divergente:" + chr(10) + f"Go {erradas[0][0]} {a!r}" + chr(10) + f"CakePHP {erradas[1][0]} {b!r}")
    if any("errada" in r[2] for r in erradas):
        raise SystemExit("A senha digitada voltou para a página")

    for n in anonimos:
        for campos in ({"email": LIA}, {"email": LIA, "password": "errada", "campo_extra": "1"}):
            status, _, _ = n.enviar(campos, caminho="/users/login")
            if status != 400:
                raise SystemExit(f"Porta {n.porta}: formulário de login alterado recebeu HTTP {status}")
    print("Go e CakePHP: o formulário de login recusa campos removidos ou adicionais com HTTP 400.")

    for n in anonimos:
        status, cab, _ = n.enviar({"email": LIA, "password": SENHA}, caminho="/users/login?redirect=%2Farticles%2Fadd",
                                  tela="/users/login?redirect=%2Farticles%2Fadd")
        if status != 302 or caminho_de(cab) != "/articles/add":
            raise SystemExit(f"Porta {n.porta}: login válido deu HTTP {status} {cab.get('Location')!r}")
    paginas = [linhas_sessao(n.pedir("/articles")[2]) for n in anonimos]
    if paginas[0] != paginas[1] or "Logado como lia@example.org" not in paginas[0]:
        raise SystemExit(f"Layout logado divergente: {paginas!r}")
    for n in anonimos:
        status, cab, _ = n.pedir("/users/logout")
        if status != 302 or caminho_de(cab) != "/users/login":
            raise SystemExit(f"Porta {n.porta}: logout deu HTTP {status}")
        if n.pedir("/articles/add")[0] != 302:
            raise SystemExit(f"Porta {n.porta}: a sessão continuou depois do logout")
    print("Go e CakePHP: 3 telas protegidas mandam para o login com ?redirect= e a API, sem ele; login inválido, válido e logout iguais.")


def linhas_sessao(corpo):
    m = re.search(r'<p class="session">(.*?)</p>', corpo, re.S)
    return " ".join(re.sub(r"<[^>]+>", " ", m.group(1)).split()) if m else ""


def comparar_escrita(portas):
    for caso, corpo, erros in INVALIDOS:
        for nome, porta in portas:
            obtido, cabecalhos = chamar(porta, status=422, corpo=json.dumps(corpo))
            if not mesmo_json(obtido, {"errors": erros}) or cabecalhos.get("Location"):
                raise SystemExit(f"{nome}: 422 inesperado em '{caso}': {obtido!r}")
    print(f"Go e CakePHP: {len(INVALIDOS)} corpos inválidos receberam o mesmo HTTP 422 e os mesmos erros.")

    # Cada aplicação cria um artigo; a outra o lê e recusa o mesmo título.
    criados = []
    try:
        for (nome, porta), (titulo, slug, autor) in zip(portas, [
            # O user_id 9 do corpo é ignorado: o autor é sempre lia (7), a usuária logada.
            ("Diário de bordo do Go", "diario-de-bordo-do-go", (7, "lia@example.org")),
            ("Diário de bordo do Cake", "diario-de-bordo-do-cake", (7, "lia@example.org")),
        ]):
            corpo = json.dumps({"id": 1, "slug": "ignorado", "title": titulo, "user_id": 9})
            artigo, cabecalhos = chamar(porta, status=201, corpo=corpo)
            criados.append(slug)
            esperado = {"id": artigo.get("id"), "title": titulo, "user_id": autor[0],
                        "user": {"id": autor[0], "email": autor[1]}, "tags": []}
            if not isinstance(artigo.get("id"), int) or artigo["id"] <= 30 or not mesmo_json(artigo, esperado):
                raise SystemExit(f"{nome}: artigo criado inesperado: {artigo!r}")
            if cabecalhos.get("Location") != f"/articles/{quote(slug)}":
                raise SystemExit(f"{nome}: Location inesperado: {cabecalhos.get('Location')!r}")
            for outro, porta_outra in portas:
                if not mesmo_json(consultar(porta_outra, f"/articles/{slug}"), artigo):
                    raise SystemExit(f"{outro}: leitura divergente do artigo criado por {nome}")
                repetido, _ = chamar(porta_outra, status=422, corpo=json.dumps({"title": titulo, "user_id": 7}))
                if not mesmo_json(repetido, {"errors": {"slug": {"_isUnique": "Já existe um artigo com este slug"}}}):
                    raise SystemExit(f"{outro}: título repetido aceito: {repetido!r}")
            print(f"{nome}: HTTP 201 com id {artigo['id']}, Location e autor; as duas aplicações leem o artigo e recusam o título repetido.")

        if args.html:
            # Um título com marcação precisa sair escapado no HTML das duas aplicações.
            titulo = "<b>Negrito</b> & \"aspas\" 'simples'"
            _, cabecalhos = chamar(portas[0][1], status=201, corpo=json.dumps({"title": titulo, "user_id": 9}))
            caminho = cabecalhos["Location"]
            criados.append(caminho.rsplit("/", 1)[1])
            comparar_html(portas, [(caminho, NAVEGADOR, 200), ("/articles", NAVEGADOR, 200)])
            _, _, tokens = pagina(portas[0][1], caminho, NAVEGADOR)
            if ("texto", titulo) not in tokens or any(t[0] == "abre" and t[1] == "b" for t in tokens):
                raise SystemExit(f"Título com marcação não foi escapado: {tokens!r}")
            print("Go e CakePHP: título com <b>, & e aspas aparece como texto nas duas páginas.")
    finally:
        if criados:
            lista = ", ".join("N'" + s + "'" for s in criados)
            excluir_artigos_teste(f"slug IN ({lista})")
            print(f"Artigos de teste removidos: {', '.join(criados)}.")


def comparar_cache(portas, go_binary, cake_root, php, php_args, pastas, duracao):
    """Cada aplicação usa o próprio cache em arquivos, compartilhado entre o
    servidor HTTP e o console: o console guarda o catálogo e o servidor o
    invalida depois do commit. Cada execução do console é um processo novo."""
    import os
    import shutil
    comandos = {
        "Go": ([str(Path(go_binary).resolve())], None),
        "CakePHP": ([php, *php_args, "bin/cake.php"], Path(cake_root).resolve()),
    }
    for nome, porta in portas:
        comando, cwd = comandos[nome]
        pasta = Path(pastas[nome])
        shutil.rmtree(pasta, ignore_errors=True)
        env = {**os.environ, "CMS_CACHE_DIR": str(pasta), "CMS_CACHE_DURATION": f"{duracao}s"}

        def listar(autor, esperado_cache):
            resultado = subprocess.run([*comando, "catalog", "list", autor, "--cached", "--format", "json"], cwd=cwd,
                                       env=env, capture_output=True, text=True, encoding="utf-8", timeout=60)
            estado = re.findall(r"cache: (hit|miss)", resultado.stderr)
            if resultado.returncode != 0 or estado != [esperado_cache]:
                raise SystemExit(f"{nome} catalog list {autor}: saída {resultado.returncode}, cache {estado}, "
                                 f"esperava {esperado_cache}\n{resultado.stdout}\n{resultado.stderr}")
            return [row["title"] for row in json.loads(resultado.stdout)]

        base = listar("all", "miss")
        if listar("all", "hit") != base or len(base) != 3:
            raise SystemExit(f"{nome}: o acerto devolveu outro catálogo")
        lia = listar("lia", "miss")
        listar("lia", "hit")

        titulo = f"Cache {nome} {uuid4().hex[:8]}"
        _, cabecalhos = chamar(porta, status=201, corpo=json.dumps({"title": titulo}))
        slug = cabecalhos["Location"].rsplit("/", 1)[1]
        try:
            if listar("all", "miss") != base + [titulo] or listar("lia", "miss") != lia + [titulo]:
                raise SystemExit(f"{nome}: o commit não invalidou o grupo articles")
            listar("all", "hit")
            chamar(porta, status=422, corpo=json.dumps({"title": titulo}))
            if listar("all", "hit") != base + [titulo]:
                raise SystemExit(f"{nome}: o rollback alterou o resultado guardado")
        finally:
            status, _, _ = sessao(porta).enviar({}, caminho=f"/articles/delete/{slug}", tela="/articles")
        if status != 302 or listar("all", "miss") != base:
            raise SystemExit(f"{nome}: a exclusão não invalidou o catálogo (HTTP {status})")
        listar("all", "hit")
        sleep(duracao + 1.5)
        listar("all", "miss")
        print(f"{nome}: miss e hit entre processos, invalidação do grupo após criar e excluir, "
              f"resultado preservado no rollback e expiração em {duracao}s.")


def comparar_mailer(go_binary, cake_root, php, php_args, smtp_lab):
    """Os dois consoles enviam o resumo do catálogo ao mesmo servidor SMTP de
    laboratório. As mensagens recebidas devem ter o mesmo envelope, os mesmos
    cabeçalhos, texto, HTML e anexo; o destinatário recusado deve voltar como
    erro do comando, sem entrega."""
    import email
    import html as html_mod
    import os
    import tempfile
    from email import policy
    pasta = Path(tempfile.mkdtemp(prefix="vereda-smtplab-"))
    lab = subprocess.Popen([str(Path(smtp_lab).resolve()), "--addr", "127.0.0.1:0", "--dir", str(pasta), "--reject", "recusar"],
                           stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, encoding="utf-8")
    try:
        pronto = lab.stdout.readline().strip()
        if not pronto.startswith("listening "):
            raise SystemExit(f"servidor SMTP de laboratório: {pronto!r}")
        ambiente = {**os.environ, "CMS_SMTP_ADDR": pronto.split()[1]}
        comandos = {
            "Go": ([str(Path(go_binary).resolve())], None),
            "CakePHP": ([php, *php_args, "bin/cake.php"], Path(cake_root).resolve()),
        }

        def rodar(nome, *args):
            comando, cwd = comandos[nome]
            return subprocess.run([*comando, "mail", "digest", *args], cwd=cwd, capture_output=True, text=True,
                                  encoding="utf-8", timeout=60, env=ambiente)

        def entregas():
            return sorted(pasta.glob("*.eml"))

        def estrutura(parte):
            if parte.is_multipart():
                return [parte.get_content_type(), [estrutura(p) for p in parte.iter_parts()]]
            return parte.get_content_type()

        def linhas(texto):
            return [linha.rstrip() for linha in texto.replace("\r\n", "\n").strip().split("\n")]

        def html_normal(texto):
            return html_mod.unescape(re.sub(r">\s+<", "><", re.sub(r"\s+", " ", texto)).strip())

        recebidas = {}
        for nome in comandos:
            antes = len(entregas())
            resultado = rodar(nome, "lia@example.org", "--name", "Lia Souza", "--cc", "rui@example.org",
                              "--bcc", "arquivo@example.org")
            saida = [l for l in resultado.stdout.splitlines() if l.strip()]
            if resultado.returncode != 0 or saida[-1:] != ["sent 3 recipient(s)"]:
                raise SystemExit(f"{nome} mail digest: saída {resultado.returncode}\n{resultado.stdout}\n{resultado.stderr}")
            novas = entregas()[antes:]
            if len(novas) != 1:
                raise SystemExit(f"{nome}: esperava uma entrega, recebi {len(novas)}")
            bruto = novas[0].read_bytes()
            envelope = json.loads(novas[0].with_suffix(".json").read_text(encoding="utf-8"))
            mensagem = email.message_from_bytes(bruto, policy=policy.default)
            texto = mensagem.get_body(("plain",))
            corpo_html = mensagem.get_body(("html",))
            anexos = [(a.get_filename(), a.get_content_type(), a.get_payload(decode=True)) for a in mensagem.iter_attachments()]
            recebidas[nome] = {
                "envelope": (envelope["from"], envelope["to"]),
                "From": str(mensagem["From"]),
                "To": str(mensagem["To"]),
                "Cc": str(mensagem["Cc"]),
                "Reply-To": str(mensagem["Reply-To"]),
                "Subject": str(mensagem["Subject"]),
                "X-Vereda-Digest": str(mensagem["X-Vereda-Digest"]),
                "Bcc ausente": b"arquivo@example.org" not in bruto.split(b"\r\n\r\n", 1)[0],
                "Message-ID e Date": bool(mensagem["Message-ID"]) and bool(mensagem["Date"]),
                "estrutura": estrutura(mensagem),
                "texto": linhas(texto.get_content()) if texto else None,
                "html": html_normal(corpo_html.get_content()) if corpo_html else None,
                "anexos": anexos,
            }
        go, cake = recebidas["Go"], recebidas["CakePHP"]
        for chave in go:
            if go[chave] != cake[chave]:
                raise SystemExit(f"mailer: {chave} divergiu\nGo: {go[chave]!r}\nCakePHP: {cake[chave]!r}")
        artigos = len(go["anexos"][0][2].decode("utf-8").strip().split("\n")) - 1 if go["anexos"] else -1
        if (go["envelope"] != ("cms@example.org", ["lia@example.org", "rui@example.org", "arquivo@example.org"])
                or not go["Bcc ausente"] or go["Subject"] != f"Resumo do catálogo: {artigos} artigo(s)"
                or len(go["anexos"]) != 1 or go["anexos"][0][:2] != ("catalogo.tsv", "text/tab-separated-values")
                or go["texto"][0] != "Olá, Lia Souza." or go["texto"][-1] != "Vereda CMS"):
            raise SystemExit(f"mailer: mensagem inesperada {go!r}")
        print(f"Go e CakePHP: resumo com {artigos} artigo(s) entregue ao SMTP de laboratório com o mesmo envelope "
              f"(To, Cc e Bcc), cabeçalhos, estrutura {go['estrutura']}, texto, HTML e anexo.")

        for nome in comandos:
            antes = len(entregas())
            resultado = rodar(nome, "recusar@example.org")
            if resultado.returncode == 0 or "550" not in resultado.stderr + resultado.stdout or len(entregas()) != antes:
                raise SystemExit(f"{nome}: a recusa 550 deveria voltar ao comando\n{resultado.stdout}\n{resultado.stderr}")
            print(f"{nome}: destinatário recusado com 550, comando terminou com código {resultado.returncode} e nada foi entregue.")
    finally:
        lab.stdin.close()
        try:
            lab.wait(timeout=10)
        except subprocess.TimeoutExpired:
            lab.kill()


def comparar_geracao_rotas(servidor_go, cake_root, php, php_args):
    """Compara a geração de rotas por destino no CMS, sem acessar o banco."""
    executaveis = (
        ([str(Path(servidor_go).resolve())], None),
        ([php, *php_args, "bin/cake.php"], Path(cake_root).resolve()),
    )
    for argumentos, codigo, url in (
        (["controller:Articles", "action:view", "primeira-pauta"], 0, "/articles/primeira-pauta"),
        (["controller:Articles", "action:view", "primeira-pauta", "#:pauta"], 0, "/articles/primeira-pauta#pauta"),
        (["_name:rota-ficticia-inexistente"], 1, None),
    ):
        for comando, cwd in executaveis:
            resultado = subprocess.run([*comando, "routes", "generate", *argumentos], cwd=cwd, text=True,
                                       encoding="utf-8", capture_output=True, timeout=30)
            geradas = [linha[2:] for linha in resultado.stdout.splitlines() if linha.startswith("> ")]
            if resultado.returncode != codigo or geradas != ([url] if url else []):
                raise SystemExit(f"routes generate {argumentos!r} divergiu:\n{resultado.stdout}\n{resultado.stderr}")
    print("Go e CakePHP: routes generate conferiu destino, parâmetro posicional, fragmento e ausência de rota.")


def comparar_i18n_init(servidor_go, cake_root, php, php_args):
    """Inicializa e protege traduções usando diretórios fictícios independentes."""
    import tempfile

    pot = b'msgid ""\nmsgstr ""\n\nmsgid "Pauta"\nmsgstr ""\n'
    translated = pot.replace(b'"Pauta"\nmsgstr ""', b'"Pauta"\nmsgstr "Editorial"')
    go_cmd = str(Path(servidor_go).resolve())
    with tempfile.TemporaryDirectory(prefix="vereda-init-po-") as temp:
        for nome in ("Go", "CakePHP"):
            fonte = Path(temp) / nome
            fonte.mkdir()
            (fonte / "editorial.pot").write_bytes(pot)
            po = fonte / "pt_BR" / "editorial.po"
            if nome == "Go":
                cmd, cwd, entrada = [go_cmd, "i18n", "init", "pt_BR", "--source", str(fonte)], None, ""
            else:
                cmd = [php, *php_args, "bin/cake.php", "i18n", "init", "pt_BR"]
                cwd, entrada = Path(cake_root).resolve(), f"{fonte}\n"
            for resposta, esperado in (("", pot), ("n\n", translated), ("y\n", pot)):
                resultado = subprocess.run(cmd, cwd=cwd, input=entrada + resposta, text=True, encoding="utf-8",
                                           capture_output=True, timeout=30)
                if resultado.returncode != 0 or not po.exists() or po.read_bytes() != esperado:
                    raise SystemExit(f"{nome} i18n init divergiu após {resposta.strip()!r}:\n"
                                     f"{resultado.stdout}\n{resultado.stderr}")
                if not resposta:
                    po.write_bytes(translated)
    print("Go e CakePHP: i18n init gerou o mesmo .po, preservou a tradução com n e substituiu com y.")


def comparar_manutencao(servidor_go, console_go, cake_root, php, php_args, banco):
    """Comandos de manutenção nas duas aplicações: rotas com nome de um
    escopo e conferência de endereços, operações nas configurações de cache
    com efeito medido pelo catálogo em cache, montagem e limpeza do cache de
    esquema e extração de mensagens para um catálogo de teste."""
    import os
    import shutil
    import tempfile
    raiz = Path(__file__).resolve().parent.parent
    pasta = Path(tempfile.mkdtemp(prefix="vereda-manutencao-"))
    cake_cmd = ([php, *php_args, "bin/cake.php"], Path(cake_root).resolve())
    comandos = {
        "Go": {"manut": ([str(Path(servidor_go).resolve())], None), "app": ([str(Path(console_go).resolve())], None)},
        "CakePHP": {"manut": cake_cmd, "app": cake_cmd},
    }
    caches = {nome: pasta / f"cache-{nome.lower()}" for nome in comandos}

    def rodar(nome, tipo, *args, entrada="", codigo=0):
        comando, cwd = comandos[nome][tipo]
        env = {**os.environ, "CMS_CACHE_DIR": str(caches[nome]), "CMS_CACHE_DURATION": "120s"}
        resultado = subprocess.run([*comando, *args], cwd=cwd, env=env, input=entrada, capture_output=True,
                                   text=True, encoding="utf-8", timeout=120)
        if codigo is not None and resultado.returncode != codigo:
            raise SystemExit(f"{nome} {' '.join(args)}: código {resultado.returncode}, esperava {codigo}\n"
                             f"{resultado.stdout}\n{resultado.stderr}")
        return resultado

    def conferir(rotulo, go, cake):
        if go != cake:
            raise SystemExit(f"{rotulo} divergiu\nGo: {go!r}\nCakePHP: {cake!r}")

    # Rotas com nome dos escopos admin: e api:.
    def tabela(texto, primeira=True):
        linhas, tabelas = [], 0
        for linha in texto.splitlines():
            if linha.startswith("| Route name"):
                tabelas += 1
                continue
            if linha.startswith("|") and (tabelas == 1 or not primeira):
                linhas.append([c.strip() for c in linha.strip("|").split("|")])
        return linhas

    cake_rotas = tabela(rodar("CakePHP", "manut", "routes").stdout)
    for prefixo in ("admin:", "api:"):
        go_saida = rodar("Go", "manut", "routes", "--prefix", prefixo, "--sort").stdout.splitlines()[1:]
        go = sorted((c[0], c[1], c[-1]) for c in (re.split(r"\s{2,}", l.strip()) for l in go_saida))
        cake = sorted((c[0], c[1], c[6]) for c in cake_rotas if c[0].startswith(prefixo))
        conferir(f"rotas {prefixo}", go, cake)
        print(f"Go e CakePHP: {len(go)} rotas com nome no escopo {prefixo} com o mesmo modelo e método.")
    for nome in comandos:
        conferir(f"{nome} routes -q", rodar(nome, "manut", "routes", "-q").stdout.strip(), "")
        if not rodar(nome, "manut", "routes", "check", codigo=1).stderr.strip():
            raise SystemExit(f"{nome} routes check sem URL não diagnosticou a falha")
    for alvo in ("/admin/articles/primeira-pauta", "/api/articles/10/tags/1", "/api/articles/10"):
        go_linha = rodar("Go", "manut", "routes", "check", alvo).stdout.splitlines()[1]
        nome_go, _, params_go = re.split(r"\s{2,}", go_linha.strip())
        nome_cake, _, padroes = tabela(rodar("CakePHP", "manut", "routes", "check", alvo).stdout)[0]
        padroes = json.loads(padroes)
        conferir(f"routes check {alvo}", (nome_go, json.loads(params_go)),
                 (nome_cake, {k: padroes.get(k) for k in json.loads(params_go)}))
    falha = rodar("Go", "manut", "routes", "check", "/nao/existe", codigo=1)
    print("Go e CakePHP: routes check reconheceu admin:articles:view, api:articles:tags:view e api:articles:view "
          f"com os mesmos parâmetros; sem rota, o Go terminou com código {falha.returncode} (o Cake usa as fallbacks).")

    # Cache: o efeito de cada comando aparece no hit ou miss do catálogo.
    for nome in comandos:
        def estado():
            resultado = rodar(nome, "app", "catalog", "list", "all", "--cached", "--format", "json")
            return re.findall(r"cache: (hit|miss)", resultado.stderr)
        sequencia = [estado(), estado()]
        rodar(nome, "manut", "cache", "clear_group", "articles", "catalog")
        sequencia += [estado(), estado()]
        rodar(nome, "manut", "cache", "clear", "catalog")
        sequencia.append(estado())
        conferir(f"{nome} cache", sequencia, [["miss"], ["hit"], ["miss"], ["hit"], ["miss"]])
        conferir(f"{nome} cache antes de clear_all", estado(), ["hit"])
        conferir(f"{nome} cache clear_all -q", rodar(nome, "manut", "cache", "clear_all", "-q").stdout.strip(), "")
        conferir(f"{nome} cache depois de clear_all", estado(), ["miss"])
        if "- catalog" not in rodar(nome, "manut", "cache", "list").stdout.splitlines():
            raise SystemExit(f"{nome}: cache list sem catalog")
        for args in (("cache", "clear", "inexistente"), ("cache", "clear_group", "inexistente")):
            rodar(nome, "manut", *args, codigo=1)
    print("Go e CakePHP: clear_group, clear e clear_all invalidaram o catálogo em cache; "
          "configuração e grupo inexistentes terminaram com código 1.")

    # Cache de esquema: as mesmas tabelas gravadas e removidas.
    def gravadas(texto):
        return sorted(re.findall(r"Cached `([^`]+)`", texto))
    modelos = Path(cake_root).resolve() / "tmp" / "cache" / "models"
    contar = {
        "Go": lambda: len(list(caches["Go"].glob("schema_default_*"))),
        "CakePHP": lambda: len(list(modelos.glob(f"{banco}_cake_model_default_*"))),
    }
    rodar("CakePHP", "manut", "schema_cache", "clear")
    go = gravadas(rodar("Go", "manut", "schema_cache", "build", "-c", "default", "-v").stdout)
    cake = gravadas(rodar("CakePHP", "manut", "schema_cache", "build", "-c", "default", "-v").stdout)
    conferir("schema_cache build", go, cake)
    conferir("arquivos do cache de esquema", contar["Go"](), contar["CakePHP"]())
    if contar["Go"]() != len(go) or "articles" not in go:
        raise SystemExit(f"schema_cache: {contar['Go']()} arquivos para {go}")
    for nome in comandos:
        rodar(nome, "manut", "schema_cache", "build", "-c", "inexistente", codigo=1)
        conferir(f"{nome} cache intacto", contar[nome](), len(go))
        rodar(nome, "manut", "schema_cache", "clear", "articles", "--connection", "default")
        conferir(f"{nome} limpeza de uma tabela", contar[nome](), len(go)-1)
        rodar(nome, "manut", "schema_cache", "clear", "--connection", "default")
    conferir("cache de esquema depois do clear", (contar["Go"](), contar["CakePHP"]()), (0, 0))
    print(f"Go e CakePHP: schema_cache build gravou as mesmas {len(go)} tabelas e clear removeu todas.")

    # Extração: o mesmo catálogo de teste a partir das duas fontes.
    fontes = {"Go": pasta / "fonte-go", "CakePHP": pasta / "fonte-cake"}
    saidas = {"Go": pasta / "locales-go", "CakePHP": pasta / "locales-cake"}
    fontes["Go"].mkdir()
    fontes["CakePHP"].mkdir()
    shutil.copy(raiz / "examples/cms/routes_i18n.go", fontes["Go"])
    shutil.copy(raiz / "reference/cakephp/src/Controller/EditorialSummaryController.php", fontes["CakePHP"])

    def extrair(nome, *extra, entrada=""):
        args = ["i18n", "extract", "--paths", str(fontes[nome]), "--output", str(saidas[nome])]
        args += ["--merge", "no", "--extract-core", "no"]
        return rodar(nome, "manut", *args, *extra, entrada=entrada)

    def catalogo(nome):
        texto = (saidas[nome] / "editorial.pot").read_text(encoding="utf-8")
        entradas, atual = set(), {}
        for linha in texto.splitlines() + [""]:
            achado = re.match(r'(msgctxt|msgid|msgid_plural) "(.*)"$', linha)
            if achado:
                atual[achado.group(1)] = achado.group(2)
            elif not linha.strip() and atual.get("msgid"):
                entradas.add((atual.get("msgctxt", ""), atual["msgid"], atual.get("msgid_plural", "")))
                atual = {}
            elif not linha.strip():
                atual = {}
        return entradas

    for nome in comandos:
        extrair(nome)
    conferir("editorial.pot", catalogo("Go"), catalogo("CakePHP"))
    antes = catalogo("Go")
    (fontes["Go"] / "extra.go").write_text('package main\n\nimport "github.com/gabrielsouto/vereda/i18n"\n\n'
                                           'func extra(t i18n.Translator) string { return t.Text("editorial", "Nova pauta") }\n',
                                           encoding="utf-8")
    (fontes["CakePHP"] / "Extra.php").write_text("<?php\necho __d('editorial', 'Nova pauta');\n", encoding="utf-8")
    for nome in comandos:
        extrair(nome, entrada="n\n")
        conferir(f"{nome} sem confirmação", catalogo(nome), antes)
        extrair(nome, "--overwrite")
    conferir("editorial.pot atualizado", catalogo("Go"), catalogo("CakePHP"))
    if catalogo("Go") != antes | {("", "Nova pauta", "")}:
        raise SystemExit(f"catálogo atualizado inesperado: {catalogo('Go')}")
    rodar("Go", "manut", "i18n", "extract", "--paths", str(pasta / "nada"), "--output", str(saidas["Go"]), codigo=1)
    for nome, extra in (("Go", "extra.go"), ("CakePHP", "Extra.php")):
        folder = fontes[nome] / "ignorar"
        folder.mkdir()
        code = ('package main\nimport "github.com/gabrielsouto/vereda/i18n"\n'
                'func ign(t i18n.Translator) { t.Text("editorial", "Ignorar") }'
                if nome == "Go" else "<?php echo __d('editorial', 'Ignorar');")
        (folder / extra).write_text(code, encoding="utf-8")
        options = ["i18n", "extract", "--paths", str(fontes[nome]), "--output", str(saidas[nome]),
                   "--merge", "yes", "--extract-core", "no", "--no-location", "--overwrite", "-p", "Caderno"]
        merged = saidas[nome] / "default.pot"
        rodar(nome, "manut", *options, "--exclude", "ignorar")
        text = merged.read_text(encoding="utf-8")
        if "#: " in text or 'msgid "Ignorar"' in text or 'msgid "Nova pauta"' not in text or "msgid_plural" not in text:
            raise SystemExit(f"{nome} catálogo unificado ou exclusões divergentes: {text}")
        rodar(nome, "manut", *options, "--files", str(fontes[nome] / extra))
        text = merged.read_text(encoding="utf-8")
        if re.findall(r'^msgid "(.+)"$', text, re.MULTILINE) != ["Nova pauta"]:
            raise SystemExit(f"{nome} não restringiu a extração ao arquivo indicado")
        result = rodar(nome, "manut", "i18n", "init", "pt_BR", "-p", "Caderno", entrada=f"{saidas[nome]}\n")
        if "caderno" not in result.stdout.lower() or (saidas[nome] / "pt_BR" / "default.po").read_bytes() != merged.read_bytes():
            raise SystemExit(f"{nome} i18n init do plugin Caderno divergiu: {result.stdout}")
    print("Go e CakePHP: plugin Caderno, seleção de arquivos, exclusão, merge e ausência de referências conferidos.")
    print(f"Go e CakePHP: i18n extract gerou o mesmo editorial.pot ({len(antes)} mensagens, com plural); "
          "sem confirmação o arquivo ficou como estava e com --overwrite ganhou a mensagem nova.")
    comparar_geracao_rotas(servidor_go, cake_root, php, php_args)
    comparar_i18n_init(servidor_go, cake_root, php, php_args)


def comparar_locks(go_binary, cake_root, php, php_args):
    """Dois processos de console disputam o mesmo lock na tabela vereda_locks
    da base de teste, primeiro só com Go, depois só com CakePHP e por fim
    misturando as duas aplicações, que dividem a tabela e o prefixo."""
    import tempfile
    comandos = {
        "Go": ([str(Path(go_binary).resolve())], None),
        "CakePHP": ([php, *php_args, "bin/cake.php"], Path(cake_root).resolve()),
    }
    pasta = Path(tempfile.mkdtemp(prefix="vereda-locks-"))

    def iniciar(nome, *args):
        comando, cwd = comandos[nome]
        processo = subprocess.Popen([*comando, "lock", *args], cwd=cwd, stdout=subprocess.PIPE,
                                    stderr=subprocess.PIPE, text=True, encoding="utf-8")
        primeira = processo.stdout.readline().strip()
        if not primeira.startswith("acquired "):
            processo.kill()
            raise SystemExit(f"{nome} lock {args!r}: esperava a aquisição, recebi {primeira!r}\n{processo.stderr.read()}")
        return processo, primeira.split()[1]

    def terminar(nome, processo):
        saida, erro = processo.communicate(timeout=60)
        if processo.returncode != 0:
            raise SystemExit(f"{nome}: saída {processo.returncode}\n{saida}\n{erro}")
        return [linha.strip() for linha in saida.splitlines() if linha.strip()]

    def rodar(nome, *args):
        comando, cwd = comandos[nome]
        resultado = subprocess.run([*comando, "lock", *args], cwd=cwd, capture_output=True, text=True,
                                   encoding="utf-8", timeout=60)
        if resultado.returncode != 0:
            raise SystemExit(f"{nome} lock {args!r}: saída {resultado.returncode}\n{resultado.stdout}\n{resultado.stderr}")
        return [linha.strip() for linha in resultado.stdout.splitlines() if linha.strip()]

    def conferir(rotulo, obtido, esperado):
        if obtido != esperado:
            raise SystemExit(f"{rotulo}: {obtido!r}, esperava {esperado!r}")

    def trabalho(arquivo):
        return arquivo.read_text(encoding="utf-8").split() if arquivo.exists() else []

    for nome in comandos:
        recurso = f"relatorio-{uuid4().hex[:8]}"
        # Exclusividade: só o titular trabalha e só o token dele libera.
        arquivo = pasta / f"{nome}-1.txt"
        a, token = iniciar(nome, "hold", recurso, "--ttl", "30", "--hold", "4", "--work", str(arquivo), "--label", "A")
        conferir(f"{nome}: concorrente", rodar(nome, "hold", recurso, "--work", str(arquivo), "--label", "B"), ["busy"])
        conferir(f"{nome}: token alheio", rodar(nome, "release", recurso, "--token", "0" * 32), ["release refused"])
        conferir(f"{nome}: estado com titular", rodar(nome, "status", recurso), ["locked"])
        conferir(f"{nome}: titular", terminar(nome, a), ["worked", "released"])
        conferir(f"{nome}: estado livre", rodar(nome, "status", recurso), ["free"])
        conferir(f"{nome}: segunda liberação", rodar(nome, "release", recurso, "--token", token), ["release refused"])
        conferir(f"{nome}: trabalho exclusivo", trabalho(arquivo), ["A"])

        # Espera com limite: desiste antes da liberação ou adquire depois dela.
        arquivo = pasta / f"{nome}-2.txt"
        a, _ = iniciar(nome, "hold", recurso, "--ttl", "30", "--hold", "4", "--work", str(arquivo), "--label", "A")
        conferir(f"{nome}: espera curta", rodar(nome, "hold", recurso, "--wait", "1", "--work", str(arquivo), "--label", "C"), ["busy"])
        espera = rodar(nome, "hold", recurso, "--wait", "15", "--work", str(arquivo), "--label", "B")
        conferir(f"{nome}: espera longa", [espera[0].split()[0], *espera[1:]], ["acquired", "worked", "released"])
        conferir(f"{nome}: titular da espera", terminar(nome, a), ["worked", "released"])
        conferir(f"{nome}: ordem do trabalho", trabalho(arquivo), ["A", "B"])

        # Expiração: outro processo adquire; o titular anterior perde o
        # trabalho e não libera a aquisição nova.
        arquivo = pasta / f"{nome}-3.txt"
        a, antigo = iniciar(nome, "hold", recurso, "--ttl", "2", "--hold", "6", "--work", str(arquivo), "--label", "A")
        sleep(2.5)
        conferir(f"{nome}: estado vencido", rodar(nome, "status", recurso), ["free"])
        b, _ = iniciar(nome, "hold", recurso, "--ttl", "30", "--hold", "7", "--work", str(arquivo), "--label", "B")
        conferir(f"{nome}: titular vencido", terminar(nome, a), ["lost", "release refused"])
        conferir(f"{nome}: aquisição nova preservada", rodar(nome, "status", recurso), ["locked"])
        conferir(f"{nome}: token vencido", rodar(nome, "release", recurso, "--token", antigo), ["release refused"])
        conferir(f"{nome}: novo titular", terminar(nome, b), ["worked", "released"])
        conferir(f"{nome}: trabalho após expiração", trabalho(arquivo), ["B"])
        print(f"{nome}: exclusividade, liberação só pelo titular, espera com limite e expiração conferidas entre processos.")

    # As duas aplicações dividem a tabela: o CakePHP vê o lock do Go e libera
    # com o token dele; o processo Go descobre a perda.
    recurso = f"relatorio-{uuid4().hex[:8]}"
    arquivo = pasta / "misto.txt"
    a, token = iniciar("Go", "hold", recurso, "--ttl", "30", "--hold", "4", "--work", str(arquivo), "--label", "Go")
    conferir("CakePHP diante do lock Go", rodar("CakePHP", "hold", recurso, "--work", str(arquivo), "--label", "Cake"), ["busy"])
    conferir("CakePHP com o token Go", rodar("CakePHP", "release", recurso, "--token", token), ["released"])
    conferir("Go depois da liberação externa", terminar("Go", a), ["lost", "release refused"])
    conferir("trabalho misto", trabalho(arquivo), [])
    print("Go e CakePHP: o mesmo lock é visto pelas duas aplicações na tabela vereda_locks.")


def comparar_fila(go_binary, cake_root, php, php_args):
    """Os dois consoles enfileiram e executam jobs na tabela vereda_jobs da
    base de teste: atraso, nova tentativa com espera, tentativas esgotadas,
    requeue, purge, reserva vencida e dois workers concorrentes, primeiro em
    cada aplicação e depois misturando as duas."""
    import tempfile
    from time import monotonic
    comandos = {
        "Go": ([str(Path(go_binary).resolve())], None),
        "CakePHP": ([php, *php_args, "bin/cake.php"], Path(cake_root).resolve()),
    }
    pasta = Path(tempfile.mkdtemp(prefix="vereda-fila-"))

    def linhas(texto):
        return [linha.strip() for linha in texto.splitlines() if linha.strip()]

    def rodar(nome, *args, codigo=0):
        comando, cwd = comandos[nome]
        resultado = subprocess.run([*comando, "queue", *args], cwd=cwd, capture_output=True, text=True,
                                   encoding="utf-8", timeout=120)
        if resultado.returncode != codigo:
            raise SystemExit(f"{nome} queue {args!r}: saída {resultado.returncode}, esperava {codigo}\n{resultado.stdout}\n{resultado.stderr}")
        return linhas(resultado.stdout)

    def iniciar(nome, *args):
        comando, cwd = comandos[nome]
        return subprocess.Popen([*comando, "queue", *args], cwd=cwd, stdout=subprocess.PIPE,
                                stderr=subprocess.PIPE, text=True, encoding="utf-8")

    def terminar(nome, processo):
        saida, erro = processo.communicate(timeout=120)
        if processo.returncode != 0:
            raise SystemExit(f"{nome}: saída {processo.returncode}\n{saida}\n{erro}")
        return linhas(saida)

    def conferir(rotulo, obtido, esperado):
        if obtido != esperado:
            raise SystemExit(f"{rotulo}: {obtido!r}, esperava {esperado!r}")

    def enfileirar(nome, fila, arquivo, rotulo, falhas=0, pausa=0, *extra, job="journal.append"):
        carga = json.dumps({"file": str(arquivo), "label": rotulo, "fail": falhas, "pause_ms": pausa})
        saida = rodar(nome, "push", job, "--queue", fila, "--payload", carga, *extra)
        if len(saida) != 1 or not re.fullmatch(r"pushed \d+", saida[0]):
            raise SystemExit(f"{nome} push: {saida!r}")
        return int(saida[0].split()[1])

    def diario(arquivo):
        return sorted(arquivo.read_text(encoding="utf-8").splitlines()) if arquivo.exists() else []

    def cenarios(quem_enfileira, quem_executa, rotulo):
        fila = f"fila-{uuid4().hex[:8]}"
        arquivo = pasta / f"{fila}.txt"
        w = quem_executa
        # Atraso: o job só fica disponível no horário previsto.
        atrasado = enfileirar(quem_enfileira, fila, arquivo, "atrasado", 0, 0, "--delay", "3")
        conferir(f"{rotulo}: worker antes do horário", rodar(w, "worker", "--queue", fila, "--name", "w1"), [])
        conferir(f"{rotulo}: status do atrasado", rodar(quem_enfileira, "status", str(atrasado)), ["pending attempts=0/3"])
        sleep(3.2)
        conferir(f"{rotulo}: worker no horário", rodar(w, "worker", "--queue", fila, "--name", "w1"),
                 [f"acked {atrasado} journal.append attempt=1"])
        conferir(f"{rotulo}: status confirmado", rodar(quem_enfileira, "status", str(atrasado)), ["done attempts=1/3"])

        # Nova tentativa só depois da espera de retry.
        segunda = enfileirar(quem_enfileira, fila, arquivo, "segunda", 1)
        inicio = monotonic()
        conferir(f"{rotulo}: retry com espera", rodar(w, "worker", "--queue", fila, "--name", "w1", "--retry-delay", "2",
                                                       "--max-jobs", "2", "--sleep", "100"),
                 [f"retry {segunda} journal.append attempt=1", f"acked {segunda} journal.append attempt=2"])
        if monotonic() - inicio < 2:
            raise SystemExit(f"{rotulo}: a segunda tentativa não respeitou a espera de 2 s")

        # Tentativas esgotadas viram falha; requeue e purge.
        nunca = enfileirar(quem_enfileira, fila, arquivo, "nunca", 5, 0, "--attempts", "2")
        conferir(f"{rotulo}: tentativas esgotadas", rodar(w, "worker", "--queue", fila, "--name", "w1"),
                 [f"retry {nunca} journal.append attempt=1", f"failed {nunca} journal.append attempt=2"])
        conferir(f"{rotulo}: status falhado", rodar(quem_enfileira, "status", str(nunca)), ["failed attempts=2/2"])
        conferir(f"{rotulo}: lista de falhas", rodar(quem_enfileira, "failed", "--queue", fila),
                 [f"{nunca} journal.append attempts=2/2 falha simulada na tentativa 2"])
        rodar(quem_enfileira, "requeue", str(atrasado), codigo=1)
        rodar(quem_enfileira, "status", "999999999", codigo=1)
        rodar(quem_enfileira, "push", "journal.append", "--payload", "{", codigo=1)
        conferir(f"{rotulo}: requeue", rodar(quem_enfileira, "requeue", str(nunca)), [f"requeued {nunca}"])
        conferir(f"{rotulo}: status depois do requeue", rodar(w, "status", str(nunca)), ["pending attempts=0/2"])
        sem_handler = enfileirar(quem_enfileira, fila, arquivo, "x", 0, 0, job="inexistente")
        conferir(f"{rotulo}: falhas e job sem handler", rodar(w, "worker", "--queue", fila, "--name", "w1"),
                 [f"retry {nunca} journal.append attempt=1", f"failed {sem_handler} inexistente attempt=1",
                  f"failed {nunca} journal.append attempt=2"])
        conferir(f"{rotulo}: erro do job sem handler", rodar(w, "failed", "--queue", fila)[-1],
                 f'{sem_handler} inexistente attempts=1/3 queue: job recusado: job "inexistente" sem handler')
        conferir(f"{rotulo}: purge", rodar(quem_enfileira, "purge_failed", "--queue", fila), ["purged 2"])
        rodar(w, "status", str(nunca), codigo=1)

        # Reserva vencida: o segundo worker retoma e o primeiro perde o desfecho.
        lento = enfileirar(quem_enfileira, fila, arquivo, "lento", 0, 6000)
        primeiro = iniciar(w, "worker", "--queue", fila, "--name", "w1", "--lease", "1", "--max-jobs", "1", "--max-runtime", "15")
        limite = monotonic() + 10
        while rodar(quem_enfileira, "status", str(lento)) != ["reserved attempts=1/3"]:
            if monotonic() > limite:
                primeiro.kill()
                raise SystemExit(f"{rotulo}: o primeiro worker não reservou o job lento")
            sleep(0.2)
        sleep(1.2)
        conferir(f"{rotulo}: worker que retoma", rodar(w, "worker", "--queue", fila, "--name", "w2"),
                 [f"acked {lento} journal.append attempt=2"])
        conferir(f"{rotulo}: worker vencido", terminar(w, primeiro), [f"lost {lento} journal.append attempt=1"])
        conferir(f"{rotulo}: status retomado", rodar(quem_enfileira, "status", str(lento)), ["done attempts=2/3"])
        conferir(f"{rotulo}: diário", diario(arquivo), ["atrasado w1", "lento w1", "lento w2", "segunda w1"])

    def concorrentes(quem_enfileira, workers, rotulo):
        fila = f"fila-{uuid4().hex[:8]}"
        arquivo = pasta / f"{fila}.txt"
        ids = [enfileirar(quem_enfileira, fila, arquivo, f"j{n}", 0, 400) for n in range(12)]
        processos = [(nome, iniciar(nome, "worker", "--queue", fila, "--name", f"w{n}", "--max-runtime", "8", "--sleep", "100"))
                     for n, nome in enumerate(workers)]
        saidas = [terminar(nome, processo) for nome, processo in processos]
        executados = sorted(int(linha.split()[1]) for saida in saidas for linha in saida if linha.startswith("acked "))
        conferir(f"{rotulo}: jobs confirmados", executados, sorted(ids))
        if any(not saida for saida in saidas):
            raise SystemExit(f"{rotulo}: um worker não recebeu job: {saidas!r}")
        registros = diario(arquivo)
        conferir(f"{rotulo}: cada job uma vez", sorted(linha.split()[0] for linha in registros), sorted(f"j{n}" for n in range(12)))
        contagem = ", ".join(f"{nome} w{n}: {len(saida)}" for n, (nome, saida) in enumerate(zip(workers, saidas)))
        print(f"{rotulo}: 12 jobs, nenhum repetido ({contagem}).")

    for nome in comandos:
        cenarios(nome, nome, nome)
        print(f"{nome}: atraso, retry com espera, falha esgotada, requeue, purge, job sem handler e reserva vencida conferidos.")
        concorrentes(nome, [nome, nome], f"{nome} com dois workers")

    cenarios("Go", "CakePHP", "Go enfileira, CakePHP executa")
    cenarios("CakePHP", "Go", "CakePHP enfileira, Go executa")
    print("Go e CakePHP: jobs enfileirados por uma aplicação foram executados, recolocados e removidos pela outra.")
    concorrentes("Go", ["Go", "CakePHP"], "Go e CakePHP disputando a mesma fila")


def comparar_logs(portas, pastas):
    """Uma requisição de diagnóstico consulta o banco, registra um evento no
    canal audit e falha com 503. As linhas novas de cada arquivo de log devem
    ter o mesmo request_id da resposta, nos níveis e canais configurados, e
    nenhuma pode conter a credencial enviada na query string."""
    nomes = ("debug", "error", "queries", "request", "audit")

    def nivel(nome, linha):
        if nome == "Go":
            achado = re.search(r"\blevel=(\w+)", linha)
        else:
            achado = re.match(r"\S+ \S+ (\w+): ", linha)
        return achado.group(1).lower() if achado else ""

    for nome, porta in portas:
        pasta = Path(pastas[nome])
        inicio = {n: (pasta / f"{n}.log").stat().st_size if (pasta / f"{n}.log").exists() else 0 for n in nomes}
        segredo = f"segredo-{uuid4().hex[:10]}"
        pedido = Request(f"http://127.0.0.1:{porta}/diagnostics/logging?q=pauta&token={segredo}",
                         headers={"Accept": "application/json"})
        try:
            resposta = urlopen(pedido, timeout=15)
        except HTTPError as erro:
            resposta = erro
        with resposta:
            corpo = json.load(resposta)
            ident = resposta.headers.get("X-Request-ID", "")
            if resposta.status != 503 or corpo != {"error": "Erro interno"} or not ident:
                raise SystemExit(f"{nome}: diagnóstico de log respondeu {resposta.status} {corpo!r} ({ident!r})")
        sleep(0.5)
        novas = {}
        for n in nomes:
            caminho = pasta / f"{n}.log"
            texto = caminho.read_bytes()[inicio[n]:].decode("utf-8") if caminho.exists() else ""
            if segredo in texto:
                raise SystemExit(f"{nome}: a credencial apareceu em {n}.log")
            novas[n] = [linha for linha in texto.splitlines() if linha.strip()]
        do_pedido = {n: [linha for linha in linhas if ident in linha] for n, linhas in novas.items()}

        def exigir(arquivo, condicao, descricao):
            if not condicao:
                raise SystemExit(f"{nome}: {arquivo}.log {descricao}:\n" + "\n".join(novas[arquivo]))

        req = do_pedido["request"]
        exigir("request", len(req) == 1 and "503" in req[0] and "token=xxxxx" in req[0] and nivel(nome, req[0]) == "info",
               "deveria ter uma linha info da requisição, com status 503 e token mascarado")
        err = do_pedido["error"]
        exigir("error", err and all(nivel(nome, l) == "error" for l in err) and "503" in err[0],
               "deveria ter a falha 503 em nível error")
        exigir("error", all(nivel(nome, l) in ("warn", "warning", "error") for l in novas["error"]),
               "recebeu nível abaixo de warning")
        sql = do_pedido["queries"]
        exigir("queries", any("LIKE" in l for l in sql) and all(nivel(nome, l) == "debug" for l in novas["queries"]),
               "deveria ter a consulta LIKE da requisição, só em debug")
        audit = do_pedido["audit"]
        exigir("audit", len(audit) == 1 and all(f in audit[0] for f in ("q=pauta", "token=xxxxx", "results=1")),
               "deveria ter o evento de auditoria mascarado")
        for arquivo, linhas in do_pedido.items():
            exigir(arquivo, all(l.count("request_id=") == 1 for l in linhas), "repetiu o request_id numa linha")
        exigir("debug", not any(("channel=" in l or "LIKE" in l) for l in novas["debug"]),
               "recebeu registro com canal")
        print(f"{nome}: request_id {ident} na requisição, no erro 503, na consulta SQL e na auditoria; "
              f"níveis e canais nos arquivos certos, credencial mascarada.")


def sql_laboratorio(banco, sql, base=""):
    """Executa SQL como administrador no contêiner do laboratório."""
    if banco == "sqlserver":
        comando = ["docker", "exec", "-i", "vereda-sqlserver-1", "sh", "-c",
                   "export SQLCMDPASSWORD=$MSSQL_SA_PASSWORD; exec /opt/mssql-tools18/bin/sqlcmd -S localhost -U sa -C -b -h -1 -W"
                   + (f" -d {base}" if base else "")]
    else:
        comando = ["docker", "exec", "-i", "vereda-mysql-1", "sh", "-c",
                   "export MYSQL_PWD=$MYSQL_ROOT_PASSWORD; exec mysql -uroot -h127.0.0.1 -N -B " + base]
    resultado = subprocess.run(comando, input=sql, capture_output=True, text=True, encoding="utf-8", timeout=60)
    if resultado.returncode != 0:
        raise SystemExit(f"SQL de laboratório falhou ({banco}): {resultado.stdout}\n{resultado.stderr}")
    return resultado.stdout


def comparar_counter_cache(go_binary, cake_root, php, php_args, banco, base_teste):
    """Sabota contadores somente na base fictícia e compara a recuperação."""
    vars_banco = ("CMS_SQLSERVER_DSN", "CMS_MYSQL_DSN", "CMS_MYSQL_URL")
    ativas = vars_banco[:1] if banco == "sqlserver" else vars_banco[1:]
    env = {k: v for k, v in os.environ.items() if k not in vars_banco or k in ativas}
    if banco == "sqlserver":
        dsn = urlparse(env.get("CMS_SQLSERVER_DSN", ""))
        correto = (dsn.hostname, dsn.port, dict(parse_qsl(dsn.query)).get("database")) == ("127.0.0.1", 11433, base_teste)
    else:
        url = urlparse(env.get("CMS_MYSQL_URL", ""))
        dsn = env.get("CMS_MYSQL_DSN", "")
        correto = ((url.hostname, url.port, url.path) == ("127.0.0.1", 13306, "/" + base_teste) and
                   re.search(r"@tcp\(127\.0\.0\.1:13306\)/" + base_teste + r"(?:\?|$)", dsn))
    if not correto:
        raise SystemExit(f"As conexões de {banco} não apontam para {base_teste}")

    def consulta(sql):
        prefixo = "SET NOCOUNT ON;\n" if banco == "sqlserver" else ""
        return sql_laboratorio(banco, prefixo + sql, base_teste)

    def linhas(sql):
        return [tuple(map(int, linha.split())) for linha in consulta(sql).splitlines() if linha.strip()]

    original = linhas("SELECT id, article_count FROM users ORDER BY id;")
    editorial = "SELECT id, editorial_total, editorial_open, editorial_priority FROM users ORDER BY id;"
    anteriores = linhas(editorial)
    if linhas("SELECT COUNT(*) FROM editorial_notes;") != [(0,)]:
        raise SystemExit("A comparação de contadores requer a fixture inicial sem notas editoriais")
    marca = "counter_" + uuid4().hex
    esperado = linhas("SELECT id, (SELECT COUNT(*) FROM articles WHERE user_id = users.id) FROM users ORDER BY id;")
    if [id for id, _ in esperado] != [7, 9] or [n for _, n in esperado] != [2, 1]:
        raise SystemExit("A base não contém os autores e os artigos da fixture inicial")
    comandos = (
        ("Go", [str(Path(go_binary).resolve())], None),
        ("CakePHP", [php, *php_args, "bin/cake.php"], Path(cake_root).resolve()),
    )
    try:
        consulta(f"""INSERT INTO editorial_notes (user_id, subject, state, priority, recorded_at, revised_at) VALUES
            (7, '{marca}', 'open', 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
            (7, '{marca}', 'open', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
            (7, '{marca}', 'closed', 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP),
            (9, '{marca}', 'closed', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);""")
        for nome, comando, cwd in comandos:
            consulta("UPDATE users SET article_count = 42, editorial_total = 42, editorial_open = 42, editorial_priority = 42;")
            for args, want in (
                (["-a", "Users", "-l", "1", "-p", "2"], [(7, 42), esperado[1]]),
                (["--limit", "1"], esperado),
                ([], esperado),
            ):
                res = subprocess.run([*comando, "counter_cache", "Articles", *args], cwd=cwd, env=env,
                                     text=True, encoding="utf-8", capture_output=True, timeout=30)
                if res.returncode != 0 or linhas("SELECT id, article_count FROM users ORDER BY id;") != want:
                    raise SystemExit(f"{nome} counter_cache divergiu: {args!r}\n{res.stdout}\n{res.stderr}")
            for args, want in (
                (["-a", "Users", "-l", "1", "-p", "2"], [(7, 42, 42, 42), (9, 1, 0, 0)]),
                (["--limit", "1", "-v"], [(7, 3, 2, 1), (9, 1, 0, 0)]),
                (["-q"], [(7, 3, 2, 1), (9, 1, 0, 0)]),
            ):
                res = subprocess.run([*comando, "counter_cache", "EditorialNotes", *args], cwd=cwd, env=env,
                                     text=True, encoding="utf-8", capture_output=True, timeout=30)
                got = linhas(editorial)
                if res.returncode or got != want or ("-q" in args and res.stdout.strip()):
                    raise SystemExit(f"{nome} EditorialNotes {args}: {got!r} != {want!r}\n{res.stdout}\n{res.stderr}")
    finally:
        consulta(f"DELETE FROM editorial_notes WHERE subject = '{marca}';")
        consulta("\n".join(f"UPDATE users SET editorial_total={total}, editorial_open={abertas}, "
                          f"editorial_priority={prioridade} WHERE id={id};" for id, total, abertas, prioridade in anteriores))
        consulta("\n".join(f"UPDATE users SET article_count = {n} WHERE id = {id};" for id, n in original))
    print("Go e CakePHP: counter_cache de Articles e EditorialNotes conferido por página, filtros e repetição.")


def comparar_sessao_padrao(projeto, cake_root, php, php_args, banco, base_teste, motor="database"):
    """Compara o ciclo do store Go com o motor correspondente do CakePHP."""
    import sqlite3
    import tempfile

    project = Path(projeto).resolve()
    fixtures = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"

    def ddl(driver):
        return project / "config" / "schema" / driver / "sessions.sql"

    with tempfile.TemporaryDirectory(prefix="vereda-sessao-padrao-") as temp:
        temp = Path(temp)
        php_path = temp / "cake.db" if motor == "database" else temp / "cake"
        if motor != "database":
            php_path.mkdir()
        php_run = subprocess.run([php, *php_args, str(fixtures / "session-fixture.php"), str(php_path), str(ddl("sqlite")), motor],
                                 cwd=Path(cake_root).resolve(), check=True, stdout=subprocess.PIPE, timeout=30)
        report = temp / "sessao.json"
        report.write_bytes(php_run.stdout)
        overlay = temp / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(project / "session_compare_test.go"):
                                                   str(fixtures / "session_compare_test.go.txt")}}), encoding="utf-8")
        def run_go(**extra):
            env = {**os.environ, "VEREDA_CAKE_SESSION_FIXTURE": str(report), "APP_SESSION_ENGINE": motor,
                   "APP_SESSION_NAME": "fixture", "APP_SESSION_MINUTES": "30", **extra}
            subprocess.run(["go", "test", "-overlay", str(overlay), "-run", "^TestComparacaoDeSessaoComCakePHP$", "-count=1", "-v", "."],
                           cwd=project, env=env, check=True, timeout=120)

        if motor != "database":
            extra = {}
            if motor in ("file", "custom"):
                partitioned = json.loads(php_run.stdout)["cookie"].get("partitioned", False)
                extra = {"APP_SESSION_PATH": "/cms", "APP_SESSION_DOMAIN": "example.test", "APP_SESSION_SAME_SITE": "strict",
                         "APP_SESSION_COOKIE_SECONDS": "120", "APP_SESSION_SECURE": "true", "APP_SESSION_HTTP_ONLY": "true",
                         "APP_SESSION_PARTITIONED": str(partitioned).lower()}
            run_go(APP_SESSION_DIR=str(temp / "go"), APP_SESSION_CACHE="fixture",
                   VEREDA_SESSION_COMPARE_CACHE_DIR=str(temp / "go-cache") if motor == "cache" else "", **extra)
            extra_info = {"file": ", atributos do cookie, rotação de ID e coleta de arquivos vencidos",
                          "custom": ", seleção do motor próprio, atributos do cookie e rotação de ID"}.get(motor, "")
            print(f"Sessão no Go e CakePHP ({motor}): gravação, leitura, atualização, revogação e expiração{extra_info} conferidas.")
            return

        driver = banco if base_teste else "sqlite"
        if driver == "sqlite":
            dsn = str(temp / "go.db")
            conn = sqlite3.connect(dsn)
            try:
                conn.executescript(ddl(driver).read_text(encoding="utf-8"))
            finally:
                conn.close()
        elif driver == "mysql":
            dsn = os.environ.get("CMS_MYSQL_DSN", "")
            if not re.search(r"@tcp\(127\.0\.0\.1:13306\)/" + base_teste + r"(?:\?|$)", dsn):
                raise SystemExit("CMS_MYSQL_DSN deve apontar para a base fictícia no MySQL local")
        else:
            dsn = os.environ.get("CMS_SQLSERVER_DSN", "")
            url = urlparse(dsn)
            if (url.hostname, url.port, dict(parse_qsl(url.query)).get("database")) != ("127.0.0.1", 11433, base_teste):
                raise SystemExit("CMS_SQLSERVER_DSN deve apontar para a base fictícia no SQL Server local")
        if base_teste:
            sql_laboratorio(driver, ddl(driver).read_text(encoding="utf-8"), base_teste)
        try:
            if driver == "sqlserver":
                sql_laboratorio(driver, "GRANT SELECT, INSERT, UPDATE, DELETE ON OBJECT::dbo.sessions TO [vereda_app];\n", base_teste)
            run_go(APP_DB_DRIVER=driver, APP_DB_DSN=dsn)
        finally:
            if base_teste:
                sql_laboratorio(driver, "DROP TABLE sessions;\n", base_teste)
    print(f"Sessão no Go ({driver}) e CakePHP (SQLite): gravação, leitura compartilhada, atualização, revogação e limpeza conferidas.")


def comparar_schemas_padrao(projeto, cake_root):
    """Aplica os schemas do esqueleto em bases de laboratório criadas aqui."""
    import sqlite3

    generated = Path(projeto).resolve() / "config" / "schema"
    reference = Path(cake_root).resolve() / "config" / "schema"
    inserts = """
INSERT INTO i18n (locale, model, foreign_key, field, content) VALUES ('pt_BR', 'Articles', 7, 'title', 'Pauta');
INSERT INTO i18n (locale, model, foreign_key, field, content) VALUES ('en_US', 'Articles', 7, 'title', 'Brief');
"""
    duplicate = "INSERT INTO i18n (locale, model, foreign_key, field, content) VALUES ('pt_BR', 'Articles', 7, 'title', 'Duplicado');"
    translation = "SELECT content FROM i18n WHERE model = 'Articles' AND foreign_key = 7 AND field = 'title' ORDER BY locale;"
    expected = ("0061ff", "2000000000", "Brief", "Pauta")

    def ddl(folder):
        return "\n".join((folder / (name + ".sql")).read_text(encoding="utf-8") for name in ("sessions", "i18n"))

    with sqlite3.connect(":memory:") as conn:
        conn.executescript(ddl(generated / "sqlite") + inserts)
        conn.execute("INSERT INTO sessions (id, data, expires) VALUES (?, ?, ?)", ("pauta", bytes.fromhex("0061ff"), 2000000000))
        try:
            conn.execute(duplicate)
        except sqlite3.IntegrityError:
            pass
        else:
            raise SystemExit("SQLite aceitou uma tradução duplicada")
        session = conn.execute("SELECT lower(hex(data)), expires FROM sessions WHERE id = 'pauta'").fetchone()
        actual = (*map(str, session), *(row[0] for row in conn.execute(translation)))
        if actual != expected:
            raise SystemExit(f"SQLite armazenou {actual!r}, esperava {expected!r}")

    mysql_duplicate = duplicate.replace("INSERT INTO", "INSERT IGNORE INTO", 1) + "\nSELECT ROW_COUNT();\n"
    sqlserver_duplicate = f"""
BEGIN TRY
    {duplicate}
    THROW 50001, 'Duplicata aceita inesperadamente', 1;
END TRY
BEGIN CATCH
    IF ERROR_NUMBER() NOT IN (2601, 2627) THROW;
END CATCH;
"""
    for banco, folder in (("mysql", reference), ("mysql", generated / "mysql"), ("sqlserver", generated / "sqlserver")):
        base = "vereda_esqueleto_" + uuid4().hex[:12]
        sql_laboratorio(banco, f"CREATE DATABASE {base};\n")
        try:
            sql = ddl(folder) + inserts
            if banco == "mysql":
                sql += "INSERT INTO sessions (id, data, expires) VALUES ('pauta', X'0061ff', 2000000000);\n"
                sql += "SELECT lower(hex(data)), expires FROM sessions WHERE id = 'pauta';\n" + mysql_duplicate
                want = (*expected[:2], "0", *expected[2:])
            else:
                sql = "SET NOCOUNT ON;\n" + sql
                sql += "INSERT INTO sessions (id, data, expires) VALUES ('pauta', 0x0061ff, 2000000000);\n"
                sql += "SELECT lower(CONVERT(varchar(8), data, 2)), expires FROM sessions WHERE id = 'pauta';\n" + sqlserver_duplicate
                want = expected
            got = tuple(sql_laboratorio(banco, sql + translation, base).split())
            if got != want:
                raise SystemExit(f"{banco} {folder}: {got!r} != {want!r}")
        finally:
            sql_laboratorio(banco, f"DROP DATABASE {base};\n")
    print("Go e CakePHP: schemas guardaram sessão binária e aceitaram dois idiomas, rejeitando tradução duplicada.")


def comparar_migracoes(go_binary, cake_root, php, php_args, banco, base_teste):
    """Aplica as mesmas versões com o runner Go e com o plugin Migrations do Cake,
    cada um em uma base vazia nova, e compara o esquema lido pela introspecção Go."""
    import os
    cake_root = Path(cake_root).resolve()
    sufixo = uuid4().hex[:12]
    bases = {"Go": f"vereda_migracao_{sufixo}_go", "CakePHP": f"vereda_migracao_{sufixo}_cake"}
    variaveis = ["CMS_SQLSERVER_DSN"] if banco == "sqlserver" else ["CMS_MYSQL_DSN", "CMS_MYSQL_URL"]
    if any(base_teste not in os.environ.get(v, "") for v in variaveis):
        raise SystemExit(f"As conexões de {banco} não apontam para {base_teste}; rode o script do banco antes.")

    def ambiente(base):
        env = {k: v for k, v in os.environ.items() if k not in ("CMS_SQLSERVER_DSN", "CMS_MYSQL_DSN", "CMS_MYSQL_URL")}
        for v in variaveis:
            env[v] = os.environ[v].replace(base_teste, base)
        return env

    for base in bases.values():
        if banco == "sqlserver":
            sql_laboratorio(banco, f"CREATE DATABASE {base};\nGO\nUSE {base};\nCREATE USER vereda_app FOR LOGIN vereda_app;\n"
                                   "ALTER ROLE db_owner ADD MEMBER vereda_app;\nGO\n")
        else:
            sql_laboratorio(banco, f"CREATE DATABASE {base} CHARACTER SET utf8mb4;\nGRANT ALL ON {base}.* TO 'vereda_app'@'%';\n")

    def executar(nome, *args, sucesso=True, entrada=None):
        if nome == "Go":
            comando, cwd = [str(Path(go_binary).resolve()), *args], None
        else:
            comando, cwd = [php, *php_args, "bin/cake.php", "migrations", *args], cake_root
        resultado = subprocess.run(comando, cwd=cwd, env=ambiente(bases[nome]), capture_output=True,
                                   text=True, encoding="utf-8", timeout=120, input=entrada)
        if (resultado.returncode == 0) != sucesso:
            raise SystemExit(f"{nome} {args!r}: saída {resultado.returncode}\n{resultado.stdout}\n{resultado.stderr}")
        return resultado.stdout + resultado.stderr

    def esquema(nome, tabela):
        resultado = subprocess.run([str(Path(go_binary).resolve()), "inspect", tabela], env=ambiente(bases[nome]),
                                   capture_output=True, text=True, encoding="utf-8", timeout=60)
        if resultado.returncode != 0:
            return None
        tabela = json.loads(resultado.stdout)
        if tabela["name"] == "notes":
            # A versão 1 das notas usa UNIQUE na coluna, com nome escolhido pelo banco.
            tabela["indexes"] = [{**i, "name": "*"} for i in tabela["indexes"]]
        return tabela

    def estado(nome):
        if nome == "Go":
            linhas = [linha.split("\t") for linha in executar("Go", "status").splitlines()]
            return {int(v): s for v, s, _ in linhas}
        saida = executar("CakePHP", "status", "--format", "json")
        saida = saida[saida.index("["):saida.rindex("]") + 1]
        return {int(m["id"]) % 10: "aplicada" if m["status"] == "up" else "pendente" for m in json.loads(saida)}

    def conferir(rotulo, versoes):
        tabelas = {}
        for nome in bases:
            obtido = {t: esquema(nome, t) for t in ("notes", "shelves", "volumes")}
            if estado(nome) != versoes:
                raise SystemExit(f"{nome} ({rotulo}): histórico {estado(nome)}, esperava {versoes}")
            tabelas[nome] = obtido
        if tabelas["Go"] != tabelas["CakePHP"]:
            raise SystemExit(f"Esquemas divergentes ({rotulo}):\nGo: {json.dumps(tabelas['Go'], indent=1)}\n"
                             f"CakePHP: {json.dumps(tabelas['CakePHP'], indent=1)}")
        print(f"{banco}, {rotulo}: Go e CakePHP com o mesmo esquema e histórico {versoes}.")
        return tabelas["Go"]

    aplicadas = {v: "aplicada" for v in range(1, 5)}
    try:
        pendentes = {v: "pendente" for v in aplicadas}
        for nome, comando, alvo in (("Go", "up", "1"), ("CakePHP", "migrate", "20260101000001")):
            saida = executar(nome, comando, "--target", alvo, "--dry-run")
            if "CREATE TABLE" not in saida.upper() or "notes" not in saida.lower():
                raise SystemExit(f"{nome}: preview da migration de notas não mostrou o SQL.")
        conferir("após preview com alvo", pendentes)
        executar("Go", "mark_migrated", "--target", "2", "--only")
        executar("CakePHP", "mark_migrated", "--target", "20260101000002", "--only")
        conferir("após registrar só a versão 2", {**pendentes, 2: "aplicada"})
        executar("Go", "down", "--count", "1", "--fake")
        executar("CakePHP", "rollback", "--fake")
        conferir("após remover a versão 2 do histórico", pendentes)
        executar("Go", "up", "--target", "2")
        executar("CakePHP", "migrate", "--target", "20260101000002")
        conferir("após migrar até a versão 2", {**pendentes, 1: "aplicada", 2: "aplicada"})
        executar("Go", "down", "--target", "1")
        executar("CakePHP", "rollback", "--target", "20260101000001")
        conferir("após reverter mantendo a versão 1", {**pendentes, 1: "aplicada"})

        executar("Go", "up")
        executar("CakePHP", "migrate")
        completo = conferir("após migrar", aplicadas)
        volumes = completo["volumes"]
        tipos = {c["name"]: c["type"] for c in volumes["columns"]}
        if tipos != {"id": "integer", "shelf_id": "integer", "title": "string", "price": "decimal",
                     "available": "boolean", "acquired_on": "date", "summary": "text"} \
                or [i["name"] for i in volumes["indexes"]] != ["volumes_price_idx", "volumes_shelf_idx", "volumes_shelf_title_unique"] \
                or volumes["foreign_keys"][0]["on_delete"] != "CASCADE":
            raise SystemExit(f"Introspecção inesperada de volumes: {volumes}")

        executar("Go", "down")
        executar("CakePHP", "rollback")
        anterior = conferir("após reverter a versão 4", {**aplicadas, 4: "pendente"})
        executar("Go", "down", "--target", "0")
        executar("CakePHP", "rollback", "-t", "0")
        vazio = conferir("após reverter tudo", {v: "pendente" for v in range(1, 5)})
        if any(vazio.values()):
            raise SystemExit(f"Tabelas restaram após o rollback completo: {vazio}")

        # Reversão sabotada: o índice da versão 4 some por fora das ferramentas,
        # então o passo que o remove falha depois de o resumo ter sido removido.
        executar("Go", "up")
        executar("CakePHP", "migrate")
        for nome, base in bases.items():
            if banco == "sqlserver":
                sql_laboratorio(banco, "DROP INDEX volumes_price_idx ON volumes;\nGO\n", base)
            else:
                sql_laboratorio(banco, "DROP INDEX volumes_price_idx ON volumes;\n", base)
        saida_go = executar("Go", "down", sucesso=False)
        executar("CakePHP", "rollback", sucesso=False)
        resumo = {nome: any(c["name"] == "summary" for c in esquema(nome, "volumes")["columns"]) for nome in bases}
        historico = {nome: estado(nome)[4] for nome in bases}
        print(f"{banco}, rollback sabotado: Go '{saida_go.strip().splitlines()[-1]}'; "
              f"resumo presente {resumo}; versão 4 {historico}.")
        if banco == "sqlserver":
            if historico["Go"] != "aplicada" or not resumo["Go"]:
                raise SystemExit("SQL Server: a transação deveria manter a versão 4 aplicada e a coluna summary.")
            sql_laboratorio(banco, "CREATE INDEX volumes_price_idx ON volumes (price);\nGO\n", bases["Go"])
            executar("Go", "down")
        else:
            if historico["Go"] != "interrompida" or resumo["Go"]:
                raise SystemExit("MySQL: o DDL confirmado deveria deixar a versão 4 interrompida, sem summary.")
            executar("Go", "up", sucesso=False)
            executar("Go", "resolve", "4", "--pending")
        if esquema("Go", "volumes") != anterior["volumes"] or estado("Go") != {**aplicadas, 4: "pendente"}:
            raise SystemExit(f"{banco}: o Go não voltou à versão 3 depois da intervenção.")
        executar("Go", "up")
        if esquema("Go", "volumes") != completo["volumes"]:
            raise SystemExit(f"{banco}: reaplicar a versão 4 não recompôs o esquema.")
        print(f"{banco}: depois da intervenção, o Go voltou à versão 3 e reaplicou a 4 com o mesmo esquema.")

        # migrations reset: lista, recusa sem confirmação, remove tudo (inclusive
        # uma tabela avulsa ligada por chave estrangeira) e reaplica as versões.
        executar("CakePHP", "migrate")
        for base in bases.values():
            ddl = "CREATE TABLE avulsa (id INT PRIMARY KEY, shelf_id INT REFERENCES shelves(id));\n"
            sql_laboratorio(banco, ddl + ("GO\n" if banco == "sqlserver" else ""), base)
        for nome in bases:
            saida = executar(nome, "reset", "--dry-run")
            if "avulsa" not in saida or "volumes" not in saida:
                raise SystemExit(f"{nome}: reset --dry-run não listou as tabelas.\n{saida}")
            executar(nome, "reset", entrada="n\n")
            if esquema(nome, "avulsa") is None:
                raise SystemExit(f"{nome}: reset recusado removeu tabelas.")
            executar(nome, "reset", entrada="y\n")
            if esquema(nome, "avulsa") is not None:
                raise SystemExit(f"{nome}: reset manteve a tabela avulsa.")
        conferir("após reset", aplicadas)
    finally:
        for base in bases.values():
            if banco == "sqlserver":
                sql_laboratorio(banco, f"ALTER DATABASE {base} SET SINGLE_USER WITH ROLLBACK IMMEDIATE;\nDROP DATABASE {base};\nGO\n")
            else:
                sql_laboratorio(banco, f"DROP DATABASE {base};\n")


parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--go", type=int, default=8081)
parser.add_argument("--cake", type=int, default=8765)
parser.add_argument("--vazia", action="store_true")
parser.add_argument("--detalhe", action="store_true", help="Verifica também a busca por slug")
parser.add_argument("--finders", action="store_true", help="Compara filtros de artigos por tag e autor")
parser.add_argument("--html", action="store_true",
                    help="Compara também as páginas HTML e a escolha entre HTML e JSON pelo Accept")
parser.add_argument("--formulario", action="store_true",
                    help="Compara o formulário HTML de criação: erros, CSRF, redirect e Flash; remove os artigos criados")
parser.add_argument("--auth", action="store_true",
                    help="Compara login, logout e o redirecionamento das rotas protegidas")
parser.add_argument("--rotas", action="store_true",
                    help="Compara o prefixo /admin e o escopo de artigos com login")
parser.add_argument("--tree", action="store_true", help="Compara árvore de categorias e rollback em base nova")
parser.add_argument("--tree-advanced", action="store_true", help="Compara escopos, remoções, recuperação e concorrência em base nova")
parser.add_argument("--recursos", action="store_true", help="Compara rotas REST nomeadas e aninhadas")
parser.add_argument("--translate", action="store_true", help="Compara idiomas e rollback de traduções")
parser.add_argument("--tags", action="store_true",
                    help="Compara tags: listas por tag, tag_string na criação e na edição; restaura os dados ao final")
parser.add_argument("--bake", action="store_true",
                    help="Compara o CRUD de Tags gerado pelo Bake do Cake e pelo bake do Vereda; restaura os dados")
parser.add_argument("--crud", action="store_true",
                    help="Compara edição e exclusão pelo navegador; restaura os dados ao final")
parser.add_argument("--timestamp", action="store_true",
                    help="Compara created/modified na gravação e no rollback, em base descartável")
parser.add_argument("--editorial", action="store_true", help="Compara Timestamp e CounterCache configuráveis em base descartável")
parser.add_argument("--eventos", action="store_true", help="Compara listeners e o evento após o commit de artigos com tags")
parser.add_argument("--catalogo", action="store_true", help="Compara catálogos com dois aliases de Table e serviço injetado")
parser.add_argument("--colecoes", action="store_true", help="Compara projeção, grupos, índices, combinações e redução dos artigos")
parser.add_argument("--validacao-composta", action="store_true", help="Compara regras nomeadas, condicionais e aninhadas em dados fictícios")
parser.add_argument("--contato", action="store_true", help="Compara o formulário sem Table em HTML e JSON")
parser.add_argument("--reverse-routing", action="store_true", help="Compara URLs por nome e destino, host e extensão")
parser.add_argument("--jornal", action="store_true", help="Compara callbacks do controller, páginas e resposta HTTP 304")
parser.add_argument("--sala-leitura", action="store_true", help="Compara Elements, Cells, blocos e temas")
parser.add_argument("--formatos", action="store_true", help="Compara HTML, JSON, XML, assets e breadcrumbs")
parser.add_argument("--utilitarios", action="store_true", help="Compara caminhos, árvores, texto, arquivos e serialização")
parser.add_argument("--plugin-catalogo", action="store_true", help="Compara configuração, bootstrap e retry do plugin de catálogo")
parser.add_argument("--console", action="store_true", help="Compara só os comandos CLI, sem servidores HTTP")
parser.add_argument("--console-go", help="Executável do console Go compilado")
parser.add_argument("--elasticsearch", help="Origem do Elasticsearch 9.2.3 para a comparação CLI")
parser.add_argument("--console-cake", help="Pasta da aplicação de referência CakePHP")
parser.add_argument("--console-php", default="php", help="Executável PHP para o console CakePHP")
parser.add_argument("--console-php-arg", action="append", default=[], help="Argumento adicional do PHP, antes do script")
parser.add_argument("--composer", default="composer", help="Composer usado pelo bake plugin do CakePHP")
parser.add_argument("--cache", action="store_true", help="Compara miss, hit, grupo, rollback e expiração do cache do catálogo")
parser.add_argument("--cache-go-dir", help="Pasta do cache em arquivos do servidor Go")
parser.add_argument("--cache-cake-dir", help="Pasta do cache em arquivos do servidor CakePHP")
parser.add_argument("--cache-duracao", type=int, default=3, help="Duração do cache, em segundos, dada aos dois servidores")
parser.add_argument("--manutencao", action="store_true", help="Compara routes, cache, schema_cache e i18n extract (sem HTTP)")
parser.add_argument("--counter-cache", action="store_true", help="Compara counter_cache numa base fictícia (sem HTTP)")
parser.add_argument("--i18n-init", action="store_true", help="Compara a criação de arquivos PO em pastas fictícias")
parser.add_argument("--geracao-rotas", action="store_true", help="Compara URLs geradas pelo console do CMS")
parser.add_argument("--instalacao-padrao", nargs="?", const="desenvolvimento", choices=("desenvolvimento", "producao"),
                    help="Compara duas aplicações novas, nas portas --go e --cake")
parser.add_argument("--console-padrao", help="Binário vereda para comparar version e benchmark via CLI")
parser.add_argument("--console-aplicacao", help="Projeto gerado para comparar comandos em desenvolvimento e produção")
parser.add_argument("--views-padrao", help="Diretório gerado pelo Bake para comparar Ajax, Flash e e-mail")
parser.add_argument("--configuracao-logs", help="Diretório gerado pelo Bake para comparar a configuração de logs")
parser.add_argument("--configuracao-cache", help="Diretório gerado pelo Bake para comparar os perfis de cache")
parser.add_argument("--configuracao-email", help="Diretório gerado pelo Bake para comparar os perfis e transportes de e-mail")
parser.add_argument("--configuracao-bancos", help="Diretório gerado pelo Bake para comparar as conexões nomeadas")
parser.add_argument("--configuracao-locale", help="Diretório gerado pelo Bake para comparar locale, tradução e fuso")
parser.add_argument("--postgres-padrao", help="Diretório gerado pelo Bake para comparar PostgreSQL")
parser.add_argument("--servidor-padrao", help="Diretório do projeto gerado para comparar o servidor de desenvolvimento")
parser.add_argument("--frankenphp-padrao", help="Projeto gerado para comparar server -f no Docker")
parser.add_argument("--escopo-plugins", action="store_true", help="Compara registro e rota de um plugin")
parser.add_argument("--compilacao-templates", help="Diretório do Bake para comparar compilação de templates")
parser.add_argument("--seeds-padrao", help="Diretório do Bake para comparar migrations e seeds (exige --console-cake)")
parser.add_argument("--cache-engines", action="store_true", help="Compara os engines de cache com os do CakePHP em Docker (exige --console-cake)")
parser.add_argument("--cache-imagem", default="vereda-cake-engines:8.5", help="Imagem PHP com phpredis, memcached e apcu (reference/cake-standard/engines)")
parser.add_argument("--cache-redis", default="127.0.0.1:16379", help="Redis host:porta para --cache-engines")
parser.add_argument("--cache-memcached", default="127.0.0.1:11211", help="Memcached host:porta para --cache-engines")
parser.add_argument("--locks-engines", action="store_true", help="Compara os engines de lock com os do CakePHP em Docker, inclusive disputa entre processos (exige --console-cake)")
parser.add_argument("--logs-engines", action="store_true", help="Compara os engines de log com os do CakePHP (exige --console-cake)")
parser.add_argument("--smtp-auth", action="store_true", help="Compara o AUTH SMTP com o SmtpTransport do CakePHP (exige --console-cake)")
parser.add_argument("--dotenv", action="store_true", help="Compara arquivos .env com o Loader da instalação CakePHP")
parser.add_argument("--chave-contador", action="store_true", help="Compara o CounterCache com bindingKey textual em SQLite")
parser.add_argument("--bake-controles", action="store_true",
                    help="Compara os campos de formulário do bake com o FormHelper do CakePHP (exige --console-cake)")
parser.add_argument("--filtros-templates", action="store_true", help="Compara os filtros do TwigView com os do pacote view (exige --console-cake)")
parser.add_argument("--protecao-formulario", help="Diretório gerado pelo Bake para comparar a proteção dos formulários")
parser.add_argument("--traducoes-registro", help="Projeto gerado para comparar traduções EAV em SQLite")
parser.add_argument("--schemas-padrao", help="Diretório gerado pelo Bake para comparar DDL de sessão e tradução no laboratório")
parser.add_argument("--sessao-padrao", help="Diretório gerado pelo Bake para comparar o store de sessões configurado")
parser.add_argument("--motor-sessao", choices=("database", "file", "cache", "custom"), default="database", help="Motor usado com --sessao-padrao")
parser.add_argument("--servidor-go", help="Executável do CMS Go, que também traz os comandos de manutenção")
parser.add_argument("--mailer", action="store_true", help="Compara o resumo do catálogo entregue a um SMTP de laboratório (sem HTTP)")
parser.add_argument("--smtp-lab", help="Executável do servidor SMTP de laboratório (examples/cms/cmd/smtplab)")
parser.add_argument("--locks", action="store_true", help="Compara locks nomeados entre processos de console (sem HTTP)")
parser.add_argument("--fila", action="store_true", help="Compara a fila de jobs entre consoles e workers concorrentes (sem HTTP)")
parser.add_argument("--logs", action="store_true", help="Compara request_id, níveis, canais e máscara de credenciais nos arquivos de log")
parser.add_argument("--log-go-dir", help="Pasta CMS_LOG_DIR do servidor Go")
parser.add_argument("--log-cake-dir", help="Pasta CMS_LOG_DIR do servidor CakePHP")
parser.add_argument("--migracoes", action="store_true", help="Compara migrations, introspecção e rollback em bases vazias novas (sem HTTP)")
parser.add_argument("--migracoes-go", help="Executável do comando migrate do CMS")
parser.add_argument("--bake-app", action="store_true", help="Compara bake de projeto, comando, template local e regeneração (sem HTTP)")
parser.add_argument("--rotulo-plugin", default="Catálogo do CMS", help="Rótulo esperado no plugin do catálogo")
parser.add_argument("--politicas-http", action="store_true", help="Compara upload, revogação de sessão, CORS e cotas")
parser.add_argument("--diagnosticos-http", action="store_true", help="Compara cabeçalhos, HTTPS e renderização dos erros")
parser.add_argument("--perfil-http", choices=("on", "off"), help="Compara o diagnóstico de desenvolvimento habilitado ou desabilitado")
parser.add_argument("--resumo-editorial", action="store_true", help="Compara mensagens, moeda, fuso e calendário do resumo editorial")
parser.add_argument("--cliente-http", action="store_true", help="Compara clientes HTTP contra o servidor local de teste")
parser.add_argument("--acesso", action="store_true", help="Compara estratégias de autenticação e escopo por autor")
parser.add_argument("--diagnosticos-log-go", help="Arquivo local do logger Go para conferir a correlação")
parser.add_argument("--diagnosticos-log-cake", help="Arquivo local do logger CakePHP para conferir a correlação")
parser.add_argument("--escrita", action="store_true",
                    help="Verifica POST /articles no banco com dados; remove os artigos criados ao final")
parser.add_argument("--banco", choices=["sqlserver", "mysql"], default="sqlserver",
                    help="Banco dos servidores comparados, usado para restaurar os dados ao final")
parser.add_argument("--base-teste", help="Base descartável criada com -BancoTeste (vereda_teste_ seguido de 12 dígitos hexadecimais)")
args = parser.parse_args()

if args.traducoes_registro:
    if not args.console_cake:
        parser.error("--traducoes-registro exige --console-cake")
    fixture = Path(__file__).resolve().parents[1] / "reference" / "cake-standard" / "records-fixture.php"
    result = subprocess.run([args.console_php, *args.console_php_arg, str(fixture)], cwd=args.console_cake,
                            check=True, stdout=subprocess.PIPE, timeout=30)
    records = json.loads(result.stdout)
    if not isinstance(records, dict) or set(records) != {"pt_BR", "en_US", "fr_FR"}:
        raise SystemExit("Resposta inesperada do TranslateBehavior")
    check = subprocess.run(["go", "test", "-v", "-run", "^TestTraducoesDeRegistro$", "-count=1", "."],
                           cwd=args.traducoes_registro, stdout=subprocess.PIPE, timeout=180,
                           env={**os.environ, "VEREDA_CAKE_RECORDS": json.dumps(records)})
    if check.returncode or b"--- PASS: TestTraducoesDeRegistro " not in check.stdout:
        raise SystemExit(check.stdout.decode(errors="replace"))
    print("Traduções EAV conferidas em pt_BR, en_US e fr_FR.")
    raise SystemExit(0)

if args.schemas_padrao:
    if not args.console_cake:
        parser.error("--schemas-padrao exige --console-cake")
    comparar_schemas_padrao(args.schemas_padrao, args.console_cake)
    raise SystemExit(0)

if args.views_padrao:
    if not args.console_cake:
        parser.error("--views-padrao exige --console-cake")
    comparar_views_padrao(args.views_padrao, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.protecao_formulario:
    if not args.console_cake:
        parser.error("--protecao-formulario exige --console-cake")
    comparar_protecao_formulario(args.protecao_formulario, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.configuracao_logs:
    if not args.console_cake:
        parser.error("--configuracao-logs exige --console-cake")
    comparar_configuracao_logs(args.configuracao_logs, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.configuracao_cache:
    if not args.console_cake:
        parser.error("--configuracao-cache exige --console-cake")
    comparar_configuracao_cache(args.configuracao_cache, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.configuracao_email:
    if not args.console_cake:
        parser.error("--configuracao-email exige --console-cake")
    comparar_configuracao_email(args.configuracao_email, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.configuracao_bancos:
    if not args.console_cake:
        parser.error("--configuracao-bancos exige --console-cake")
    comparar_configuracao_bancos(args.configuracao_bancos, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.compilacao_templates:
    if not args.console_cake:
        parser.error("--compilacao-templates exige --console-cake")
    comparar_compilacao_templates(args.compilacao_templates, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.seeds_padrao:
    if not args.console_cake:
        parser.error("--seeds-padrao exige --console-cake")
    comparar_seeds_padrao(args.seeds_padrao, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.cache_engines:
    if not args.console_cake:
        parser.error("--cache-engines exige --console-cake")
    comparar_cache_engines(args.console_cake, args.cache_imagem, args.cache_redis, args.cache_memcached)
    raise SystemExit(0)

if args.locks_engines:
    if not args.console_cake:
        parser.error("--locks-engines exige --console-cake")
    comparar_locks_engines(args.console_cake, args.cache_imagem, args.cache_redis, args.cache_memcached)
    raise SystemExit(0)

if args.logs_engines:
    if not args.console_cake:
        parser.error("--logs-engines exige --console-cake")
    comparar_logs_engines(args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.smtp_auth:
    if not args.console_cake:
        parser.error("--smtp-auth exige --console-cake")
    comparar_smtp_auth(args.console_cake, args.console_php)
    raise SystemExit(0)

if args.chave_contador:
    if not args.console_cake:
        parser.error("--chave-contador exige --console-cake")
    env = {**os.environ, "VEREDA_CAKE_PHP": args.console_php, "VEREDA_CAKE_APP": str(Path(args.console_cake).resolve())}
    subprocess.run(["go", "-C", "examples/cms", "test", ".", "-run", "^TestCounterCachePorCodigo$", "-count=1", "-v"],
                   cwd=Path(__file__).resolve().parents[1], env=env, check=True, timeout=180)
    raise SystemExit(0)

if args.dotenv:
    if not args.console_cake:
        parser.error("--dotenv exige --console-cake")
    env = {**os.environ, "VEREDA_CAKE_PHP": args.console_php, "VEREDA_CAKE_APP": str(Path(args.console_cake).resolve())}
    subprocess.run(["go", "test", "github.com/gabrielsouto/vereda/config", "-run", "^TestDotenvComoCake$", "-count=1", "-v"],
                   cwd=Path(__file__).resolve().parents[1], env=env, check=True, timeout=180)
    raise SystemExit(0)

if args.bake_controles:
    if not args.console_cake:
        parser.error("--bake-controles exige --console-cake")
    comparar_bake_controles(args.console_cake, args.console_php)
    raise SystemExit(0)

if args.filtros_templates:
    if not args.console_cake:
        parser.error("--filtros-templates exige --console-cake")
    comparar_filtros_templates(args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.escopo_plugins:
    if not args.console_cake:
        parser.error("--escopo-plugins exige --console-cake")
    comparar_escopo_plugins(args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.frankenphp_padrao:
    if not args.console_cake:
        parser.error("--frankenphp-padrao exige --console-cake")
    comparar_frankenphp(args.frankenphp_padrao, args.console_cake)
    raise SystemExit(0)

if args.servidor_padrao:
    if not args.console_cake:
        parser.error("--servidor-padrao exige --console-cake")
    comparar_diretorio_publico(args.servidor_padrao, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.postgres_padrao:
    if not args.console_cake:
        parser.error("--postgres-padrao exige --console-cake")
    comparar_postgres(args.postgres_padrao, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.configuracao_locale:
    if not args.console_cake:
        parser.error("--configuracao-locale exige --console-cake")
    comparar_configuracao_locale(args.configuracao_locale, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.console_aplicacao:
    import tempfile
    if not args.console_cake:
        parser.error("--console-aplicacao exige --console-cake")
    with tempfile.TemporaryDirectory(prefix="vereda-console-") as directory:
        binary = Path(directory) / ("app.exe" if os.name == "nt" else "app")
        subprocess.run(["go", "build", "-o", str(binary), "."], cwd=args.console_aplicacao, check=True, timeout=180)
        comparar_console_padrao(binary, args.console_cake, args.console_php, args.console_php_arg, args.console_aplicacao)
    raise SystemExit(0)

if args.console_padrao:
    if not args.console_cake:
        parser.error("--console-padrao exige --console-cake")
    comparar_console_padrao(args.console_padrao, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.instalacao_padrao:
    comparar_instalacao_padrao((args.go, args.cake), producao=args.instalacao_padrao == "producao")
    raise SystemExit(0)

if args.geracao_rotas:
    if not args.servidor_go or not args.console_cake:
        parser.error("--geracao-rotas exige --servidor-go e --console-cake")
    comparar_geracao_rotas(args.servidor_go, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)

if args.i18n_init:
    if not args.servidor_go or not args.console_cake:
        parser.error("--i18n-init exige --servidor-go e --console-cake")
    comparar_i18n_init(args.servidor_go, args.console_cake, args.console_php, args.console_php_arg)
    raise SystemExit(0)
grava_dados = any((args.formulario, args.tags, args.bake, args.crud, args.escrita, args.validacao_composta, args.contato, args.politicas_http, args.acesso,
                  args.auth, args.cache, args.timestamp, args.editorial, args.eventos, args.rotas, args.tree, args.tree_advanced, args.translate))
if args.base_teste is not None and not re.fullmatch(r"vereda_teste_[0-9a-f]{12}", args.base_teste):
    parser.error("--base-teste deve seguir o formato vereda_teste_ seguido de 12 dígitos hexadecimais minúsculos")
if args.sessao_padrao:
    if not args.console_cake:
        parser.error("--sessao-padrao exige --console-cake")
    if args.motor_sessao != "database" and args.base_teste:
        parser.error("--base-teste é usado somente com --motor-sessao database")
    comparar_sessao_padrao(args.sessao_padrao, args.console_cake, args.console_php, args.console_php_arg, args.banco,
                          args.base_teste, args.motor_sessao)
    raise SystemExit(0)
if grava_dados and (not args.base_teste or args.vazia):
    parser.error("Os cenários de escrita precisam de --base-teste com dados fictícios, sem --vazia")
SERVIDOR = args.banco
portas = [("Go", args.go), ("CakePHP", args.cake)]

if args.counter_cache:
    if not args.servidor_go or not args.console_cake or not args.base_teste or args.vazia:
        parser.error("--counter-cache exige --servidor-go, --console-cake e --base-teste com a fixture")
    comparar_counter_cache(args.servidor_go, args.console_cake, args.console_php, args.console_php_arg,
                           args.banco, args.base_teste)
    raise SystemExit(0)

esperado = []
if not args.vazia:
    for artigo, titulo, autor, email in [
        (10, "Primeira pauta", 7, "lia@example.org"),
        (20, "Mapa da feira", 9, "rui@example.org"),
        (30, "Notas de campo", 7, "lia@example.org"),
    ]:
        esperado.append({"id": artigo, "title": titulo, "user_id": autor, "user": {"id": autor, "email": email}})

if args.migracoes:
    if not args.migracoes_go or not args.console_cake or not args.base_teste:
        parser.error("--migracoes exige --migracoes-go, --console-cake e --base-teste")
    comparar_migracoes(args.migracoes_go, args.console_cake, args.console_php, args.console_php_arg, args.banco, args.base_teste)
    if not (args.bake_app or args.console):
        raise SystemExit(0)

if args.manutencao:
    if not args.servidor_go or not args.console_go or not args.console_cake:
        parser.error("--manutencao exige --servidor-go, --console-go e --console-cake")
    comparar_manutencao(args.servidor_go, args.console_go, args.console_cake, args.console_php, args.console_php_arg, args.banco)
    if not (args.mailer or args.locks or args.fila or args.bake_app or args.console):
        raise SystemExit(0)

if args.mailer:
    if not args.console_go or not args.console_cake or not args.smtp_lab:
        parser.error("--mailer exige --console-go, --console-cake e --smtp-lab")
    comparar_mailer(args.console_go, args.console_cake, args.console_php, args.console_php_arg, args.smtp_lab)
    if not (args.locks or args.fila or args.bake_app or args.console):
        raise SystemExit(0)

if args.locks:
    if not args.console_go or not args.console_cake:
        parser.error("--locks exige --console-go e --console-cake")
    comparar_locks(args.console_go, args.console_cake, args.console_php, args.console_php_arg)
    if not (args.fila or args.bake_app or args.console):
        raise SystemExit(0)

if args.fila:
    if not args.console_go or not args.console_cake:
        parser.error("--fila exige --console-go e --console-cake")
    comparar_fila(args.console_go, args.console_cake, args.console_php, args.console_php_arg)
    if not (args.bake_app or args.console):
        raise SystemExit(0)

if args.bake_app:
    if not args.console_cake:
        parser.error("--bake-app exige --console-cake")
    comparar_bake_app(Path(__file__).resolve().parent.parent, args.console_cake, args.console_php,
                      args.console_php_arg, args.composer)
    if not args.console:
        raise SystemExit(0)

if args.elasticsearch:
    if not args.console_go or not args.console_cake:
        parser.error("--elasticsearch exige --console-go e --console-cake")
    comparar_elasticsearch(args.console_go, args.console_cake, args.console_php, args.console_php_arg, args.elasticsearch, esperado)
    raise SystemExit(0)

if args.console:
    if not args.console_go or not args.console_cake:
        parser.error("--console exige --console-go e --console-cake")
    comparar_console(args.console_go, args.console_cake, args.console_php, args.console_php_arg, esperado)
    raise SystemExit(0)

total = len(esperado)
paginacao = {"count": total, "totalCount": total, "perPage": 20, "pageCount": 1, "currentPage": 1,
             "requestedPage": 1, "start": 1 if total else 0, "end": total, "hasPrevPage": False, "hasNextPage": False}
for nome, porta in portas:
    obtido = consultar(porta)
    if not mesmo_json(obtido, {"articles": esperado, "paging": paginacao}):
        raise SystemExit(f"{nome} divergiu da fixture: {obtido!r}")
    print(f"{nome}: HTTP 200, application/json, {len(obtido['articles'])} artigo(s), campos, ordem e paginação conferidos.")
    if args.detalhe:
        ausente = {"error": "Recurso não encontrado"}
        for slug, artigo in zip(("primeira-pauta", "mapa-da-feira", "notas-de-campo"), esperado):
            detalhe = consultar(porta, f"/articles/{slug}")
            if not mesmo_json(detalhe, {**artigo, "tags": TAGS_FIXTURE[slug]}):
                raise SystemExit(f"{nome}: artigo inesperado em {slug}: {detalhe!r}")
        slug_ausente = "primeira-pauta" if args.vazia else "artigo-inexistente"
        if consultar(porta, f"/articles/{slug_ausente}", 404) != ausente:
            raise SystemExit(f"{nome}: JSON de artigo ausente inesperado")
        print(f"{nome}: busca por slug conferida, inclusive HTTP 404 em JSON.")

# Combinações de page e limit, inclusive valores que o Cake converte com (int).
PAGINAS = ["?limit=2", "?limit=2&page=2", "?limit=2&page=3", "?page=2abc&limit=%201", "?page=abc&limit=0",
           "?limit=500", "?page=0", "?page=-1&limit=-5", "?page=2", "?page=99999999999999999999"]
for consulta in PAGINAS:
    respostas = []
    for nome, porta in portas:
        try:
            respostas.append((200, consultar(porta, "/articles" + consulta)))
        except SystemExit:
            respostas.append((404, consultar(porta, "/articles" + consulta, 404)))
    if respostas[0] != respostas[1]:
        raise SystemExit(f"Paginação divergente em {consulta}: Go {respostas[0]!r}, CakePHP {respostas[1]!r}")
print(f"Go e CakePHP: {len(PAGINAS)} combinações de page e limit com o mesmo status, artigos e paginação.")

if args.finders:
    filtros = [
        ({"tag": "go", "author": LIA, "limit": 1}, [10], 1),
        ({"tag": "go", "author": RUI}, [], 0),
        ({"tag": "", "author": LIA}, [30], 1),
        ({"author": LIA, "limit": 1, "page": 2}, [30], 2),
        ({"author": "' OR 1=1"}, [], 0),
    ]
    for consulta, ids, contagem in filtros:
        caminho = "/articles?" + urlencode(consulta)
        if args.vazia:
            ids, contagem = [], 0
        status = 404 if args.vazia and consulta.get("page") == 2 else 200
        go, cake = [consultar(porta, caminho, status) for _, porta in portas]
        if go != cake:
            raise SystemExit(f"Finders com resultados diferentes em {caminho}: {go!r} / {cake!r}")
        if status == 200:
            artigos = [artigo for artigo in esperado if artigo["id"] in ids]
            if go["articles"] != artigos or go["paging"]["totalCount"] != contagem:
                raise SystemExit(f"Resultado inesperado dos finders em {caminho}: {go!r}")
    if args.html and not args.vazia:
        caminho = "/articles?" + urlencode({"author": LIA, "limit": 1})
        for nome, porta in portas:
            status, _, tokens = pagina(porta, caminho, NAVEGADOR)
            proximas = [
                dict(attrs)["href"]
                for tipo, tag, *resto in tokens
                if tipo == "abre" and tag == "a"
                for attrs in resto
                if dict(attrs).get("rel") == "next"
            ]
            if status != 200 or len(proximas) != 1:
                raise SystemExit(f"{nome}: link de próxima página ausente ou ambíguo")
            proxima = consultar(porta, proximas[0])
            if [artigo["id"] for artigo in proxima["articles"]] != [30] or proxima["paging"]["totalCount"] != 2:
                raise SystemExit(f"{nome}: link de próxima página não preservou o finder por autor")
    print("Go e CakePHP: finders por tag e autor, carregamento de Users e paginação conferidos.")

if grava_dados:
    conferir_base_teste(portas)

if args.timestamp:
    comparar_timestamp(portas)

if args.editorial:
    comparar_editorial(portas)

if args.eventos:
    comparar_eventos(portas)

if args.catalogo:
    comparar_catalogo(portas, esperado)
if args.logs:
    if not args.log_go_dir or not args.log_cake_dir:
        parser.error("--logs exige --log-go-dir e --log-cake-dir")
    comparar_logs(portas, {"Go": args.log_go_dir, "CakePHP": args.log_cake_dir})
if args.cache:
    if not (args.console_go and args.console_cake and args.cache_go_dir and args.cache_cake_dir):
        parser.error("--cache exige --console-go, --console-cake, --cache-go-dir e --cache-cake-dir")
    comparar_cache(portas, args.console_go, args.console_cake, args.console_php, args.console_php_arg,
                   {"Go": args.cache_go_dir, "CakePHP": args.cache_cake_dir}, args.cache_duracao)
if args.colecoes:
    comparar_colecoes(portas, esperado)
if args.validacao_composta:
    comparar_validacao_composta(portas)
if args.contato:
    comparar_contato(portas)
if args.reverse_routing:
    comparar_reverse_routing(portas)
if args.jornal:
    comparar_jornal(portas)
if args.sala_leitura:
    comparar_sala(portas, esperado)
if args.formatos:
    comparar_formatos(portas, esperado)
if args.utilitarios:
    comparar_utilitarios(portas, esperado)
if args.plugin_catalogo:
    comparar_plugin_catalogo(portas, esperado, args.rotulo_plugin)
if args.politicas_http:
    comparar_politicas_http(portas)
if args.diagnosticos_http:
    comparar_diagnosticos(portas, {"Go": args.diagnosticos_log_go, "CakePHP": args.diagnosticos_log_cake})
if args.perfil_http:
    comparar_perfil(portas, args.perfil_http == "on")
if args.resumo_editorial:
    comparar_resumo_editorial(portas, esperado)
if args.cliente_http:
    comparar_cliente_http(portas)
if args.acesso:
    comparar_acesso(portas, esperado)

if args.html and not args.vazia:
    comparar_html(portas)
    comparar_links_artigo(portas)

if args.formulario:
    comparar_formulario(portas)

if args.auth:
    comparar_auth(portas)

if args.rotas:
    comparar_rotas(portas)

if args.tree:
    comparar_tree(portas)

if args.tree_advanced:
    comparar_tree_avancado(portas)

if args.recursos:
    comparar_recursos(portas, args.vazia)

if args.translate:
    comparar_translate(portas)

if args.tags:
    comparar_tags(portas)

if args.bake:
    comparar_bake(portas)

if args.crud:
    comparar_crud(portas)

if args.escrita:
    comparar_escrita(portas)
