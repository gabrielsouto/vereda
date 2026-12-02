"""Diagnóstico de POST /api/pedidos com quatro clientes no SQL Server."""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
import json
import os
from pathlib import Path
import re
import secrets
import threading
from urllib.parse import parse_qs, urlsplit

from medir import sql
from pedidos import Criacoes, HttpStatusError, WORKERS, start_apps, verify_baseline


def observar_deadlocks(stack, tag):
    sql(f"""
        CREATE EVENT SESSION [{tag}] ON SERVER
        ADD EVENT sqlserver.xml_deadlock_report
        ADD TARGET package0.ring_buffer
        WITH (MAX_DISPATCH_LATENCY = 1 SECONDS);
    """, "master")
    stack.callback(sql, f"DROP EVENT SESSION [{tag}] ON SERVER;", "master")
    sql(f"ALTER EVENT SESSION [{tag}] ON SERVER STATE=START;", "master")


def ler_deadlocks(tag, database, client):
    rows = sql(f"""
        DECLARE @dados xml;
        SELECT @dados = CAST(t.target_data AS xml)
        FROM sys.dm_xe_session_targets t
        JOIN sys.dm_xe_sessions s ON s.address = t.event_session_address
        WHERE s.name = '{tag}' AND t.target_name = 'ring_buffer';

        SELECT e.value('@timestamp', 'varchar(40)'),
               d.exist('resource-list/*[contains(@objectname, "dbo.item_pedido")]')
        FROM @dados.nodes('/RingBufferTarget/event[@name="xml_deadlock_report"]') events(e)
        CROSS APPLY e.nodes('data/value/deadlock') graph(d)
        WHERE d.exist('process-list/process[@clientapp="{client}" and @currentdbname="{database}"]') = 1
        ORDER BY e.value('@timestamp', 'varchar(40)');
    """, "master")
    return [{"utc": row.split("|")[0], "chave_item_pedido": row.endswith("|1")} for row in rows]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--app", required=True, choices=("Go", "CakePHP"))
    parser.add_argument("--snapshot", required=True, choices=("ON", "OFF"))
    parser.add_argument("--tentativas", type=int, default=40)
    parser.add_argument("--output", required=True, type=Path)
    args = parser.parse_args()
    if args.tentativas < WORKERS or args.tentativas % WORKERS:
        parser.error(f"use um múltiplo de {WORKERS} tentativas")

    dsn = urlsplit(os.getenv("LIVRARIA_SQLSERVER_DSN", ""))
    database = parse_qs(dsn.query).get("database", [""])[0]
    if ((dsn.hostname, dsn.port) != ("127.0.0.1", 11433) or os.getenv("LIVRARIA_ESCRITA") != "1"
            or not re.fullmatch(r"livraria_teste_[0-9a-f]{12}", database)):
        parser.error("prepare uma base nova com scripts/livraria-local.ps1 -Escrita")
    verify_baseline(database)
    livros = int(sql("SELECT COUNT(*) FROM dbo.livro;", database)[0])
    version = sql("SELECT CAST(SERVERPROPERTY('ProductVersion') AS varchar(40));", database)[0]
    sql(f"ALTER DATABASE [{database}] SET READ_COMMITTED_SNAPSHOT {args.snapshot} WITH NO_WAIT;", "master")
    expected = "1" if args.snapshot == "ON" else "0"
    if sql("SELECT is_read_committed_snapshot_on FROM sys.databases WHERE database_id = DB_ID();", database) != [expected]:
        raise ValueError("READ_COMMITTED_SNAPSHOT divergiu da configuração pedida")

    tag = "Concorrencia" + secrets.token_hex(5)
    client = tag + args.app
    statuses = Counter()
    with ExitStack() as stack:
        ports, _ = start_apps(stack, dsn, database, {args.app: client})
        observar_deadlocks(stack, tag)
        writes = Criacoes(database, ports[args.app], timeout=40)
        start = threading.Barrier(WORKERS)

        def enviar(_):
            start.wait(timeout=60)
            try:
                writes.enviar()
            except HttpStatusError as e:
                return str(e.status)
            return "201"

        with ThreadPoolExecutor(max_workers=WORKERS) as pool:
            statuses.update(pool.map(enviar, range(args.tentativas)))
        writes.verificar(statuses["201"])
        deadlocks = ler_deadlocks(tag, database, client)

    result = {"app": args.app, "sql_server": version, "livros": livros, "snapshot": args.snapshot,
              "clientes": WORKERS, "tentativas": args.tentativas, "http": dict(statuses),
              "pedidos_confirmados": statuses["201"], "deadlocks": deadlocks}
    args.output.write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"{args.app} / RCSI {args.snapshot}: HTTP {dict(statuses)}, {len(deadlocks)} deadlocks, estado gravado conferido.")


if __name__ == "__main__":
    main()
