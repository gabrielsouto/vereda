"""Benchmark local de GET /articles no Windows. Execute conforme o README."""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
from datetime import datetime, timezone
import http.client
import json
import math
import os
from pathlib import Path
import re
import secrets
import socket
import statistics
import subprocess
import sys
import tempfile
import time
from urllib.parse import parse_qs, urlparse

import psutil


ROOT = Path(__file__).resolve().parents[1]
PORTS = {"Go": 18082, "CakePHP": 18766}
WARM_SECONDS = 5
ROUND_SECONDS = 15
SQL_REQUESTS = 20
ROUTES = {
    "articles": "/articles",
    "finders": "/articles?tag=go&author=lia%40example.org&limit=1",
}


def sql(batch, database="vereda_cms"):
    command = [
        "docker", "exec", "-i", "vereda-sqlserver-1", "sh", "-c",
        'export SQLCMDPASSWORD="$MSSQL_SA_PASSWORD"; exec /opt/mssql-tools18/bin/sqlcmd '
        '-S localhost -U sa -C -b -I -l 5 -t 20 -d "$1" -h -1 -W -w 4096 -s "|"',
        "sh", database,
    ]
    result = subprocess.run(command, input="SET NOCOUNT ON;\n" + batch, text=True, capture_output=True)
    if result.returncode:
        raise RuntimeError(result.stdout + result.stderr)
    return [line.strip() for line in result.stdout.splitlines() if line.strip()]


def request(name, path):
    conn = http.client.HTTPConnection("127.0.0.1", PORTS[name], timeout=15)
    try:
        conn.request("GET", path, headers={"Connection": "close", "Accept": "application/json"})
        res = conn.getresponse()
        body = res.read()
        if res.status != 200 or res.headers.get_content_type() != "application/json":
            raise RuntimeError(f"{name}: HTTP {res.status}, tipo {res.getheader('Content-Type')}")
        return body
    finally:
        conn.close()


def check(name, path, expected):
    if request(name, path) != expected[name]:
        raise RuntimeError(f"{name}: corpo diferente da resposta validada")


def start(stack, cmd, cwd, env, name):
    proc = subprocess.Popen(cmd, cwd=cwd, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    stack.callback(proc.wait)
    stack.callback(proc.terminate)
    for _ in range(100):
        if proc.poll() is not None:
            raise RuntimeError(f"Falha ao iniciar {name} na porta {PORTS[name]}")
        try:
            with socket.create_connection(("127.0.0.1", PORTS[name]), timeout=.1):
                break
        except OSError:
            time.sleep(.1)
    else:
        raise RuntimeError(f"{name} não ficou pronto")
    # Vincula a medição de memória ao processo que efetivamente atende a porta.
    server = psutil.Process(proc.pid)
    if not any(c.laddr.port == PORTS[name] and c.status == psutil.CONN_LISTEN for c in server.net_connections("tcp")):
        raise RuntimeError(f"{name} não é dono da porta de teste")
    return server


def collect_sql(tag, apps, do_request, database="vereda_cms", concurrency=1):
    events = []
    clients = " OR ".join(f"sqlserver.client_app_name=N'{app}'" for app in apps.values())
    for event in ("sql_batch_completed", "rpc_completed"):
        events.append(f"""ADD EVENT sqlserver.{event}(
            ACTION(sqlserver.client_app_name)
            WHERE ({clients}))""")
    sql(f"CREATE EVENT SESSION [{tag}] ON SERVER {', '.join(events)} "
        "ADD TARGET package0.ring_buffer WITH (MAX_DISPATCH_LATENCY=1 SECONDS);", database)
    try:
        sql(f"ALTER EVENT SESSION [{tag}] ON SERVER STATE=START;", database)
        with ThreadPoolExecutor(max_workers=concurrency) as pool:
            for name in apps:
                list(pool.map(do_request, [name] * SQL_REQUESTS))
        # Esta consulta à DMV força o envio dos buffers aos targets da sessão.
        lines = sql(f"""
            DECLARE @doc xml;
            SELECT @doc = CAST(t.target_data AS xml)
            FROM sys.dm_xe_session_targets t
            JOIN sys.dm_xe_sessions s ON s.address=t.event_session_address
            WHERE s.name='{tag}' AND t.target_name='ring_buffer';
            SELECT e.value('(action[@name="client_app_name"]/value/text())[1]', 'varchar(128)'),
                   e.value('@name','varchar(64)'),
                   REPLACE(REPLACE(COALESCE(e.value('(data[@name="batch_text"]/value/text())[1]', 'varchar(2048)'),
                           e.value('(data[@name="statement"]/value/text())[1]', 'varchar(2048)')),CHAR(13),' '),CHAR(10),' ')
            FROM @doc.nodes('/RingBufferTarget/event') x(e);
        """, database)
        summary = {}
        for name, app in apps.items():
            counts = Counter()
            for line in lines:
                client, event, statement = line.split("|", 2)
                if client.strip() == app:
                    counts[(event.strip(), statement.strip())] += 1
            summary[name] = [{"evento": e, "sql": s, "vezes": n} for (e, s), n in counts.items()]
        return summary
    finally:
        sql(f"DROP EVENT SESSION [{tag}] ON SERVER;", database)


def count_sql(tag, apps, path, expected, database):
    summary = collect_sql(tag, apps, lambda name: check(name, path, expected), database)
    for name, events in summary.items():
        for marker in ("OFFSET", "COUNT("):
            count = sum(e["vezes"] for e in events
                        if "JOIN USERS" in e["sql"].upper() and marker in e["sql"].upper())
            if count != SQL_REQUESTS:
                raise RuntimeError(f"Contagem SQL incompleta em {name}: {events}")
    return summary


def measure(name, server, path, expected):
    latencies = []
    memory = []
    start_time = time.perf_counter_ns()
    next_sample = start_time
    end = start_time
    while end - start_time < ROUND_SECONDS * 1e9:
        begin = time.perf_counter_ns()
        body = request(name, path)
        end = time.perf_counter_ns()
        if body != expected[name]:
            raise RuntimeError(f"{name}: JSON divergiu durante a medição")
        latencies.append((end - begin) / 1e6)
        if end >= next_sample:
            memory.append(server.memory_info().rss / 2**20)
            next_sample = end + 250_000_000
    elapsed = (end - start_time) / 1e9
    latencies.sort()
    return {"app": name, "pedidos": len(latencies), "segundos": round(elapsed, 4),
            "p95_ms": round(latencies[math.ceil(.95 * len(latencies)) - 1], 3),
            "req_s": round(len(latencies) / elapsed, 3),
            "rss_mediana_MiB": round(statistics.median(memory), 3),
            "rss_max_amostrado_MiB": round(max(memory), 3), "amostras_rss": len(memory)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cake", type=Path, required=True, help="Diretório do esqueleto CakePHP preparado")
    parser.add_argument("--php", required=True, help="Executável PHP com intl, mbstring e PDO_SQLSRV")
    parser.add_argument("--php-arg", action="append", default=[], help="Argumento adicional para o PHP")
    parser.add_argument("--rota", choices=ROUTES, default="articles", help="Listagem padrão ou finders por tag e autor")
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    dsn = os.environ["CMS_SQLSERVER_DSN"]
    url = urlparse(dsn)
    database = parse_qs(url.query).get("database", [""])[0]
    if ((url.hostname, url.port) != ("127.0.0.1", 11433)
            or not re.fullmatch(r"vereda_cms|vereda_teste_[0-9a-f]{12}", database)):
        raise ValueError("Prepare o banco local com scripts/sqlserver-local.ps1 -BancoTeste")
    if (args.cake / "config/app_local.php").read_bytes() != (ROOT / "reference/cakephp/config/app_local.php").read_bytes():
        raise ValueError("Atualize config/app_local.php no esqueleto conforme o README")
    tag = "VeredaBench" + secrets.token_hex(5)
    apps = {name: tag + name for name in PORTS}
    php = [args.php, *args.php_arg, "-d", "opcache.enable_cli=1"]
    verify_php = ('exit(extension_loaded("pdo_sqlsrv") && function_exists("opcache_get_status")'
                  ' && opcache_get_status(false)["opcache_enabled"] ? 0 : 1);')
    subprocess.run([*php, "-r", verify_php], check=True)
    path = ROUTES[args.rota]
    metadata = {
        "commit": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
        "go": subprocess.check_output(["go", "version"], text=True).strip(),
        "php_pdo_sqlsrv": subprocess.check_output(
            [*php, "-r", 'echo PHP_VERSION, " / ", phpversion("pdo_sqlsrv");'], text=True).strip(),
        "cakephp": subprocess.check_output(
            [*php, "-r", 'require "vendor/autoload.php"; echo Composer\\InstalledVersions::getPrettyVersion("cakephp/cakephp");'],
            cwd=args.cake, text=True).strip(),
        "sql_server": sql("SELECT CAST(SERVERPROPERTY('ProductVersion') AS varchar(40));", database)[0],
    }
    started = datetime.now(timezone.utc).isoformat()
    with tempfile.TemporaryDirectory() as tmp, ExitStack() as stack:
        binary = Path(tmp) / "vereda-cms.exe"
        subprocess.run(["go", "build", "-o", binary, "."], cwd=ROOT / "examples/cms", check=True)
        servers = {
            "Go": start(stack, [binary], ROOT, dict(os.environ, CMS_HTTP_ADDR=f"127.0.0.1:{PORTS['Go']}",
                        CMS_SQLSERVER_DSN=dsn + "&app+name=" + apps["Go"]), "Go"),
            "CakePHP": start(stack, [*php, "-S", f"127.0.0.1:{PORTS['CakePHP']}", "-t", "webroot", "webroot/index.php"],
                        args.cake, dict(os.environ, SECURITY_SALT=secrets.token_hex(32), VEREDA_BENCH_APP=apps["CakePHP"]), "CakePHP"),
        }
        verify = [sys.executable, ROOT / "scripts/comparar-artigos.py", "--go", str(PORTS["Go"]),
                  "--cake", str(PORTS["CakePHP"])]
        if args.rota == "finders":
            verify.append("--finders")
        subprocess.run(verify, check=True)
        expected = {name: request(name, path) for name in PORTS}
        if json.loads(expected["Go"]) != json.loads(expected["CakePHP"]):
            raise ValueError("As respostas da rota medida divergem")
        for name in PORTS:
            until = time.monotonic() + WARM_SECONDS
            while time.monotonic() < until:
                check(name, path, expected)
        queries = count_sql(tag, apps, path, expected, database)
        rounds = []
        for pair in range(4):
            for name in (list(PORTS) if pair % 2 == 0 else list(reversed(PORTS))):
                row = measure(name, servers[name], path, expected)
                rounds.append(dict(par=pair + 1, **row))
                print(f"Par {pair + 1}: {row}", flush=True)
    result = {"inicio_utc": started, "rota": path, "banco": database, "ambiente": metadata,
              "concorrencia": 1, "aquecimento_s_por_app": WARM_SECONDS,
              "segundos_por_rodada": ROUND_SECONDS, "pedidos_auditados_por_app": SQL_REQUESTS,
              "bytes_json": {n: len(b) for n, b in expected.items()}, "eventos_sql": queries, "rodadas": rounds}
    args.output.write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
