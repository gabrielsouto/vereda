"""Compara a consulta e a criação de pedidos em Go e CakePHP no SQL Server."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
from datetime import datetime, timezone
from functools import partial
import http.client
import json
import os
from pathlib import Path
import platform
import re
import secrets
import subprocess
from tempfile import TemporaryDirectory
from textwrap import fill
import threading
import time
from urllib.parse import parse_qs, urlencode, urlsplit, urlunsplit

from livraria import IMAGES, WORKERS, docker, execute, measure
from medir import ROOT, SQL_REQUESTS, collect_sql, sql


LEITURA = "/pedidos/1"
ESCRITA = "/api/pedidos"
PEDIDO = {
    "data": "2026-01-13T05:06:07", "cliente_id": 1, "funcionario_id": 2,
    "itens": [{"livro_id": 1, "quantidade": 2}, {"livro_id": 3, "quantidade": 1}],
}
BASELINE = ["1|2025-01-01T12:00:00|1|2|1|1|2", "1|2025-01-01T12:00:00|1|2|2|3|1",
            "2|2025-01-02T12:00:00|2|3|NULL|NULL|NULL"]
AQUECIMENTO_LEITURA = 5
AQUECIMENTO_ESCRITA = 40


class HttpStatusError(ValueError):
    def __init__(self, status, message):
        super().__init__(message)
        self.status = status


def request(port, path, *, method="GET", payload=None, status=200, timeout=15):
    headers = {"Connection": "close", "Accept": "application/json"}
    if payload is not None:
        headers["Content-Type"] = "application/json"
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=timeout)
    try:
        conn.request(method, path, payload, headers)
        res = conn.getresponse()
        raw = res.read()
        if res.status != status:
            raise HttpStatusError(res.status, f"{method} {path} na porta {port}: HTTP {res.status}: {raw[:250]!r}")
        if res.headers.get_content_type() != "application/json":
            raise ValueError(f"{method} {path} na porta {port} devolveu uma resposta que não é JSON")
        return raw, res.getheader("Location")
    finally:
        conn.close()


def start_apps(stack, local, database, apps):
    ports, containers = {}, {}
    for name in apps:
        image = IMAGES[name]
        app_key = "app name" if name == "Go" else "app_name"
        query = urlencode({"database": database, "encrypt": "true",
                           "TrustServerCertificate": "true", app_key: apps[name]})
        userinfo = local.netloc.rsplit("@", 1)[0]
        dsn = urlunsplit(("sqlserver", f"{userinfo}@sqlserver:1433", "", query, ""))
        # Os contêineres recebem o DSN pelo ambiente. Portas locais são escolhidas pelo Docker.
        container = docker("run", "--rm", "-d", "--network", "vereda_default", "--cpus", str(WORKERS),
                           "--log-driver", "none", "-p", "127.0.0.1::8080",
                           "-e", "LIVRARIA_SQLSERVER_DSN", "-e", "LIVRARIA_ESCRITA", image,
                           env=dict(os.environ, LIVRARIA_SQLSERVER_DSN=dsn, LIVRARIA_ESCRITA="1"))
        stack.callback(docker, "stop", container)
        containers[name] = container
        binding = docker("port", container, "8080/tcp")
        ports[name] = int(binding.removeprefix("127.0.0.1:"))
        for _ in range(60):
            try:
                request(ports[name], LEITURA)
                break
            except OSError:
                time.sleep(.2)
        else:
            raise RuntimeError(f"{name} não ficou pronto na porta {ports[name]}")
    return ports, containers


def snapshot(database):
    # Inclui pedidos sem itens para detectar registros incompletos.
    return sql("""
        SELECT p.id, CONVERT(varchar(19),p.data,126), p.cliente_id, p.funcionario_id,
               i.id, i.livro_id, i.quantidade
        FROM dbo.pedido p LEFT JOIN dbo.item_pedido i ON i.pedido_id=p.id
        ORDER BY p.id, i.id;
    """, database)


def verify_baseline(database):
    current_ids = sql("SELECT IDENT_CURRENT('dbo.pedido'), IDENT_CURRENT('dbo.item_pedido');", database)
    if snapshot(database) != BASELINE or current_ids != ["2|2"]:
        raise ValueError("Prepare uma base nova da livraria antes de medir a escrita")


class Criacoes:
    def __init__(self, database, port, timeout=15):
        self.database = database
        self.port = port
        self.timeout = timeout
        self.payload = json.dumps(PEDIDO, separators=(",", ":")).encode()
        self.results = {}
        self.lock = threading.Lock()

    def enviar(self):
        raw, location = request(self.port, ESCRITA, method="POST", payload=self.payload, status=201, timeout=self.timeout)
        order = json.loads(raw)
        order_id = order["id"]
        items = order["itens"]
        item_ids = [item["id"] for item in items]
        expected = {**PEDIDO, "id": order_id, "itens": [
            {**item, "id": item_id, "pedido_id": order_id}
            for item, item_id in zip(PEDIDO["itens"], item_ids)
        ]}
        if (location != f"{ESCRITA}/{order_id}" or order_id <= 2 or len(item_ids) != 2
                or item_ids[0] <= 2 or item_ids[0] >= item_ids[1] or order != expected):
            raise ValueError(f"Resposta da criação de pedido divergiu: {order!r}")
        with self.lock:
            if order_id in self.results:
                raise ValueError(f"Pedido repetido na resposta: {order_id}")
            self.results[order_id] = items
        return {"json": order, "location": location, "bytes": len(raw)}

    def verificar(self, count):
        expected = list(BASELINE)
        for order_id, items in sorted(self.results.items()):
            for item in items:
                values = (order_id, PEDIDO["data"], PEDIDO["cliente_id"], PEDIDO["funcionario_id"],
                          item["id"], item["livro_id"], item["quantidade"])
                expected.append("|".join(map(str, values)))
        if len(self.results) != count or snapshot(self.database) != expected:
            raise ValueError("O estado gravado no banco divergiu das respostas HTTP")

    def verificar_e_restaurar(self, count):
        self.verificar(count)
        # O sqlcmd limita o tamanho de uma linha de entrada. As listas continuam
        # na mesma instrução, em linhas curtas mesmo com centenas de pedidos.
        order_ids = fill(", ".join(map(str, self.results)), width=100)
        item_ids = fill(", ".join(str(item["id"]) for items in self.results.values() for item in items), width=100)
        sql(f"""
            SET XACT_ABORT ON;
            BEGIN TRANSACTION;
            DELETE FROM dbo.item_pedido WITH (TABLOCKX) WHERE id IN ({item_ids});
            DELETE FROM dbo.pedido WITH (TABLOCKX) WHERE id IN ({order_ids});
            IF EXISTS (SELECT 1 FROM dbo.pedido WHERE id > 2)
                OR EXISTS (SELECT 1 FROM dbo.item_pedido WHERE id > 2)
                THROW 50000, N'Base ocupada por outra gravação.', 1;
            DBCC CHECKIDENT ('dbo.pedido', RESEED, 2) WITH NO_INFOMSGS;
            DBCC CHECKIDENT ('dbo.item_pedido', RESEED, 2) WITH NO_INFOMSGS;
            COMMIT;
        """, self.database)
        verify_baseline(self.database)


def audit(tag, name, client, send, database, concurrency, flow):
    events = collect_sql(tag, {name: client}, lambda _: send(), database, concurrency)[name]
    operations = {"SELECT": 0, "INSERT": 0, "auxiliares": 0}
    target = r"(?:DBO\.)?(?:PEDIDO|ITEM_PEDIDO|LIVRO|CLIENTE|FUNCIONARIO)\b"
    for event in events:
        statement = re.sub(r'[\[\]"]', "", event["sql"]).upper()
        if re.search(r"\bINSERT\s+(?:INTO\s+)?" + target, statement):
            kind = "INSERT"
        elif re.search(r"\bSELECT\b.*\bFROM\s+" + target, statement):
            kind = "SELECT"
        else:
            kind = "auxiliares"
        operations[kind] += event["vezes"]
    expected = (2, 0) if flow == "leitura" else (7, 3)
    if (operations["SELECT"], operations["INSERT"]) != tuple(n * SQL_REQUESTS for n in expected):
        raise ValueError(f"Contagem SQL inesperada em {name} ({flow}): {operations!r}; {events[:5]!r}")
    return {"eventos": events, "contagem": operations}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--segundos-leitura", type=int, default=8)
    parser.add_argument("--pedidos-escrita", type=int, default=600)
    parser.add_argument("--pares", type=int, default=4)
    parser.add_argument("--livros", type=int, default=20000)
    args = parser.parse_args()
    if args.segundos_leitura < 3 or args.pedidos_escrita < WORKERS or args.pares < 1 or args.livros < 4:
        parser.error("use pelo menos 3 segundos, 4 pedidos por rodada, 1 par e 4 livros")

    local = urlsplit(os.getenv("LIVRARIA_SQLSERVER_DSN", ""))
    database = parse_qs(local.query).get("database", [""])[0]
    if ((local.hostname, local.port) != ("127.0.0.1", 11433)
            or os.getenv("LIVRARIA_ESCRITA") != "1" or not re.fullmatch(r"livraria_teste_[0-9a-f]{12}", database)):
        parser.error("prepare a base fictícia com scripts/livraria-local.ps1 -Escrita")
    verify_baseline(database)
    if sql("SELECT COUNT(*) FROM dbo.livro;", database) != [str(args.livros)]:
        parser.error("o total de livros da base é diferente de --livros")
    # A leitura dos próprios itens durante a criação não deve aguardar itens de
    # outros pedidos em andamento. A opção vale para as duas aplicações.
    sql(f"ALTER DATABASE [{database}] SET READ_COMMITTED_SNAPSHOT ON WITH NO_WAIT;", "master")
    if sql("SELECT is_read_committed_snapshot_on FROM sys.databases WHERE database_id = DB_ID();", database) != ["1"]:
        raise ValueError("O banco do benchmark não está com READ_COMMITTED_SNAPSHOT ativo")

    tag = "Pedidos" + secrets.token_hex(5)
    apps = {name: tag + name for name in IMAGES}
    started = datetime.now(timezone.utc).isoformat()
    rounds, queries = [], []
    with ExitStack() as stack:
        ports, containers = start_apps(stack, local, database, apps)
        read_bodies = {name: request(port, LEITURA)[0] for name, port in ports.items()}
        pedido = json.loads(read_bodies["Go"])
        if (pedido != json.loads(read_bodies["CakePHP"]) or pedido["id"] != 1
                or [item["id"] for item in pedido["itens"]] != [1, 2]):
            raise ValueError("As respostas da consulta de pedido divergiram")

        def check_read(name):
            if request(ports[name], LEITURA)[0] != read_bodies[name]:
                raise ValueError(f"JSON da consulta mudou em {name}")

        creations = {}
        for name, port in ports.items():
            writes = Criacoes(database, port)
            creations[name] = writes.enviar()
            writes.verificar_e_restaurar(1)
        if creations["Go"]["json"] != creations["CakePHP"]["json"] or creations["Go"]["location"] != creations["CakePHP"]["location"]:
            raise ValueError("As respostas da criação de pedido divergiram")
        for port in ports.values():
            writes = Criacoes(database, port)
            with ThreadPoolExecutor(max_workers=WORKERS) as pool:
                list(pool.map(lambda _: writes.enviar(), range(SQL_REQUESTS)))
            writes.verificar_e_restaurar(SQL_REQUESTS)
        print("Equivalência confirmada na consulta e na criação, incluindo os registros no SQL Server.", flush=True)

        for flow in ("leitura", "escrita"):
            for name in apps:
                if flow == "leitura":
                    execute(partial(check_read, name), until=time.perf_counter() + AQUECIMENTO_LEITURA)
                else:
                    writes = Criacoes(database, ports[name])
                    execute(writes.enviar, count=AQUECIMENTO_ESCRITA)
                    writes.verificar_e_restaurar(AQUECIMENTO_ESCRITA)
            for concurrency in (1, WORKERS):
                for name in apps:
                    if flow == "leitura":
                        send = partial(check_read, name)
                    else:
                        writes = Criacoes(database, ports[name])
                        send = writes.enviar
                    info = audit(tag, name, apps[name], send, database, concurrency, flow)
                    if flow == "escrita":
                        writes.verificar_e_restaurar(SQL_REQUESTS)
                    row = dict(operacao=flow, concorrencia=concurrency, app=name, **info)
                    queries.append(row)
                    print(flow, concurrency, name, row["contagem"], flush=True)

                for pair in range(args.pares):
                    for name in (list(apps) if pair % 2 == 0 else list(reversed(apps))):
                        if flow == "leitura":
                            check = partial(check_read, name)
                            options = {"seconds": args.segundos_leitura}
                        else:
                            verify_baseline(database)
                            writes = Criacoes(database, ports[name])
                            check = writes.enviar
                            options = {"count": args.pedidos_escrita}
                        row = dict(operacao=flow, par=pair + 1,
                                   **measure(name, containers[name], check, concurrency, **options))
                        if flow == "escrita":
                            writes.verificar_e_restaurar(args.pedidos_escrita)
                        rounds.append(row)
                        print(row, flush=True)

        with TemporaryDirectory() as tmp:
            binary = Path(tmp) / "livraria"
            docker("cp", containers["Go"] + ":/usr/local/bin/livraria", str(binary))
            go_version = subprocess.check_output(["go", "version", binary], text=True).strip().rsplit(": ", 1)[-1]
        metadata = {
            "sistema_cliente": platform.platform(),
            "docker": docker("version", "--format", "{{.Server.Version}}"),
            "recursos_docker": docker("info", "--format", "{{.NCPU}} CPUs / {{.MemTotal}} bytes"),
            "go": go_version,
            "php": docker("exec", containers["CakePHP"], "php", "-r", "echo PHP_VERSION;"),
            "cakephp": docker("exec", containers["CakePHP"], "php", "-r",
                             r'require "vendor/autoload.php"; echo Composer\InstalledVersions::getPrettyVersion("cakephp/cakephp");'),
            "pdo_sqlsrv": docker("exec", containers["CakePHP"], "php", "-r", "echo phpversion('pdo_sqlsrv');"),
            "processos_cake": len(docker("top", containers["CakePHP"], "-o", "pid,comm").splitlines()) - 1,
            "imagens": {name: docker("image", "inspect", "-f", "{{.Id}}", image) for name, image in IMAGES.items()},
            "build_sql_server": sql("SELECT CAST(SERVERPROPERTY('ProductVersion') AS varchar(40));", database)[0],
            "read_committed_snapshot": True,
            "commit_aplicacoes": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
        }
    result = {
        "inicio_utc": started, "livros": args.livros, "cpus_por_app": WORKERS,
        "aquecimento_leitura_s_por_app": AQUECIMENTO_LEITURA, "aquecimento_escrita_por_app": AQUECIMENTO_ESCRITA,
        "requisicoes_auditadas_por_app": SQL_REQUESTS, "ambiente": metadata,
        "leitura": {"rota": f"GET {LEITURA}", "segundos_por_rodada": args.segundos_leitura,
                    "dados": pedido, "bytes_json": {name: len(body) for name, body in read_bodies.items()}},
        "escrita": {"rota": f"POST {ESCRITA}", "pedidos_por_rodada": args.pedidos_escrita,
                    "entrada": PEDIDO, "respostas_antes_da_medicao": creations},
        "sql": queries, "rodadas": rounds,
    }
    args.output.write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
