"""Mede a mesma página da livraria em Go e CakePHP, em contêineres separados."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
from datetime import datetime, timezone
from functools import partial
import http.client
from itertools import repeat
import json
import math
import os
from pathlib import Path
import re
import secrets
import statistics
import subprocess
import sys
import threading
import time
from urllib.parse import parse_qs, urlencode, urlsplit, urlunsplit

from medir import ROOT, SQL_REQUESTS, collect_sql, sql


PATH = "/livros?page=3&limit=20"
PORTS = {"Go": 19091, "CakePHP": 19766}
IMAGES = {"Go": "vereda-livraria-go:bench", "CakePHP": "vereda-livraria-cake:bench"}
WORKERS = 4


def docker(*args, env=None):
    return subprocess.run(["docker", *args], check=True, text=True, capture_output=True, env=env).stdout.strip()


def body(name):
    conn = http.client.HTTPConnection("127.0.0.1", PORTS[name], timeout=12)
    try:
        conn.request("GET", PATH, headers={"Connection": "close", "Accept": "application/json"})
        res = conn.getresponse()
        raw = res.read()
        if (res.status, res.headers.get_content_type()) != (200, "application/json"):
            raise ValueError(f"{name} devolveu HTTP {res.status}: {raw[:250]!r}")
        return raw
    finally:
        conn.close()


def wait_ready(name):
    for _ in range(60):
        try:
            body(name)
            return
        except OSError:
            time.sleep(.2)
    raise RuntimeError(f"{name} não respondeu na porta {PORTS[name]}")


def execute(check, *, until=None, count=None):
    latencies = []
    requests = repeat(None) if count is None else range(count)
    for _ in requests:
        if until is not None and time.perf_counter() >= until:
            break
        started = time.perf_counter()
        check()
        latencies.append((time.perf_counter() - started) * 1000)
    return latencies


def memory_mib(container):
    usage = docker("stats", "--no-stream", "--format", "{{.MemUsage}}", container)
    value = usage.split("/")[0].strip()
    match = re.fullmatch(r"([0-9.]+)(B|KiB|MiB|GiB)", value)
    if not match:
        raise ValueError(f"Memória não interpretada para {container}: {usage}")
    return float(match[1]) * {"B": 2**-20, "KiB": 2**-10, "MiB": 1, "GiB": 1024}[match[2]]


def measure(name, container, check, concurrency, seconds=None, *, count=None):
    # Docker mede o contêiner da aplicação inteiro, incluindo todos os workers PHP.
    stop = threading.Event()

    def sample():
        values = []
        while not stop.is_set():
            values.append(memory_mib(container))
            stop.wait(1)
        return values

    with ThreadPoolExecutor(max_workers=concurrency + 1) as pool:
        samples = pool.submit(sample)
        started = time.perf_counter()
        if count is None:
            futures = [pool.submit(execute, check, until=started + seconds) for _ in range(concurrency)]
        else:
            per_worker, rest = divmod(count, concurrency)
            futures = [pool.submit(execute, check, count=per_worker + (worker < rest)) for worker in range(concurrency)]
        try:
            latencies = sorted(ms for future in futures for ms in future.result())
            elapsed = time.perf_counter() - started
        finally:
            stop.set()
        memory = samples.result()
    return {
        "app": name, "concorrencia": concurrency, "segundos": round(elapsed, 4),
        "pedidos": len(latencies), "req_s": round(len(latencies) / elapsed, 3),
        "p95_ms": round(latencies[math.ceil(.95 * len(latencies)) - 1], 3),
        "memoria_mediana_MiB": round(statistics.median(memory), 3),
        "memoria_max_amostrada_MiB": round(max(memory), 3), "amostras_memoria": len(memory),
    }


def audit(tag, apps, expected, database, concurrency):
    def validate(name):
        if body(name) != expected[name]:
            raise ValueError(f"JSON mudou na auditoria de {name}")

    result = {}
    for app, events in collect_sql(tag, apps, validate, database, concurrency).items():
        counts = {"pagina": 0, "autores": 0, "total": 0, "eventos_driver": 0}
        for event in events:
            statement, calls = event["sql"].upper(), event["vezes"]
            if "SELECT" in statement and "JOIN AUTOR_LIVRO" in statement:
                counts["autores"] += calls
            elif "FROM LIVRO" in statement and "COUNT(" in statement:
                counts["total"] += calls
            elif "FROM LIVRO" in statement and "OFFSET" in statement:
                counts["pagina"] += calls
            else:
                counts["eventos_driver"] += calls
        if any(counts[k] != SQL_REQUESTS for k in ("pagina", "autores", "total")):
            raise ValueError(f"Contagem SQL inesperada de {app}: {counts!r}; {events[:5]!r}")
        result[app] = {"contagem": counts, "eventos": events}
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--segundos", type=int, default=12)
    parser.add_argument("--pares", type=int, default=4)
    parser.add_argument("--livros", type=int, default=20000)
    args = parser.parse_args()
    if args.segundos < 3 or args.pares < 1 or args.livros < 60:
        parser.error("use pelo menos três segundos, um par e 60 livros")

    local = urlsplit(os.environ["LIVRARIA_SQLSERVER_DSN"])
    database = parse_qs(local.query).get("database", [""])[0]
    if (local.hostname, local.port) != ("127.0.0.1", 11433) or not re.fullmatch(r"livraria_teste_[0-9a-f]{12}", database):
        parser.error("prepare a base local com scripts/livraria-local.ps1")
    tag = "Livraria" + secrets.token_hex(5)
    apps = {name: tag + name for name in PORTS}
    started = datetime.now(timezone.utc).isoformat()
    rounds = []
    with ExitStack() as stack:
        containers = {}
        for name, port in PORTS.items():
            app_key = "app name" if name == "Go" else "app_name"
            options = urlencode({"database": database, "encrypt": "true", "TrustServerCertificate": "true", app_key: apps[name]})
            userinfo = local.netloc.rsplit("@", 1)[0]
            dsn = urlunsplit(("sqlserver", f"{userinfo}@sqlserver:1433", "", options, ""))
            container = docker("run", "--rm", "-d", "--network", "vereda_default", "--cpus", str(WORKERS),
                               "--log-driver", "none", "-p", f"127.0.0.1:{port}:8080",
                               "-e", "LIVRARIA_SQLSERVER_DSN", IMAGES[name],
                               env=dict(os.environ, LIVRARIA_SQLSERVER_DSN=dsn))
            stack.callback(docker, "stop", container)
            containers[name] = container
            wait_ready(name)
        subprocess.run([sys.executable, ROOT / "scripts/comparar-livraria.py", "--go", str(PORTS["Go"]),
                        "--cake", str(PORTS["CakePHP"]), "--livros", str(args.livros)], check=True)
        expected = {name: body(name) for name in PORTS}
        if json.dumps(json.loads(expected["Go"]), sort_keys=True) != json.dumps(json.loads(expected["CakePHP"]), sort_keys=True):
            raise ValueError("Respostas divergentes na página usada pela carga")

        def check(name):
            if body(name) != expected[name]:
                raise ValueError(f"{name} devolveu JSON diferente durante a medição")

        for name in PORTS:
            execute(partial(check, name), until=time.perf_counter() + 5)
        metadata = {
            "versao_php": docker("exec", containers["CakePHP"], "php", "-r", "echo PHP_VERSION;"),
            "versao_pdo_sqlsrv": docker("exec", containers["CakePHP"], "php", "-r", "echo phpversion('pdo_sqlsrv');"),
            "processos_cake": len(docker("top", containers["CakePHP"], "-o", "pid,comm").splitlines()) - 1,
            "imagens": {n: docker("image", "inspect", "-f", "{{.Id}}", tag) for n, tag in IMAGES.items()},
            "sql_server": sql("SELECT CAST(SERVERPROPERTY('ProductVersion') AS varchar(40));", database)[0],
        }
        queries = {}
        for concurrency in (1, WORKERS):
            queries[concurrency] = audit(tag, apps, expected, database, concurrency)
            print(concurrency, {app: details["contagem"] for app, details in queries[concurrency].items()}, flush=True)
        for concurrency in (1, WORKERS):
            for pair in range(args.pares):
                for name in (list(PORTS) if pair % 2 == 0 else list(reversed(PORTS))):
                    row = dict(par=pair + 1, **measure(name, containers[name], partial(check, name), concurrency, args.segundos))
                    rounds.append(row)
                    print(row, flush=True)
    result = {
        "inicio_utc": started, "livros": args.livros, "rota": PATH, "cpus_por_app": WORKERS,
        "aquecimento_s_por_app": 5, "pedidos_auditados_por_app": SQL_REQUESTS, "ambiente": metadata,
        "bytes_json": {n: len(b) for n, b in expected.items()}, "sql": queries, "rodadas": rounds,
    }
    args.output.write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
