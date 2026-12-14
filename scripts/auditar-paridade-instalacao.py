"""Valida o índice de evidências incrementais, sem confundir testes Go com paridade."""
import argparse
from collections import Counter
import json
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
ITEMS = {f"IP-{n:02}" for n in range(1, 45)}

def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, stderr=subprocess.PIPE).decode().strip()

def read(relative):
    return (ROOT / relative).read_text(encoding="utf-8")

def inventory_keys(inventory):
    """Retorna chaves exatas; nenhum prefixo de namespace comprova paridade."""
    keys = {}
    def add(key, item):
        if item not in ITEMS or key in keys:
            raise ValueError(f"entrada inválida ou duplicada no inventário: {key}")
        keys[key] = item

    for file, entry in inventory["esqueleto"].items():
        add(f"file:{file}", entry["item"])
    for mode in ("dev", "producao"):
        commands = inventory["comandos"][mode]
        if not commands:
            raise ValueError(f"inventário de comandos vazio: {mode}")
        for name, entry in commands.items():
            add(f"command:{mode}:{name}", entry["item"])
            # A ajuda completa permanece no inventário; cada opção longa
            # declarada nela também exige evidência individual.
            for option in sorted(set(re.findall(r"(?m)^\\s*(?:-[a-zA-Z0-9],?\\s+)?(--[a-zA-Z0-9][a-zA-Z0-9_-]*)", entry["ajuda"]))):
                add(f"option:{mode}:{name}:{option}", entry["item"])
    for file, entry in inventory["api"].items():
        for symbol in entry["simbolos"]:
            add(f"api:{file}:{symbol}", entry["item"])
    if not inventory["api"] or not inventory["esqueleto"]:
        raise ValueError("inventário incompleto: API/esqueleto vazios")
    return keys


def coverage(inventory, entries):
    keys = inventory_keys(inventory)
    covered = set()
    for entry in entries:
        for key in entry.get("covers", []):
            if key not in keys:
                raise ValueError(f"evidência aponta para chave ausente: {key}")
            if keys[key] != entry["item"]:
                raise ValueError(f"evidência associada a frente incorreta: {key}")
            if entry["status"] == "verificado":
                covered.add(key)
    missing = sorted(set(keys) - covered)
    return {
        "total": len(keys),
        "verified": len(covered),
        "missing": len(missing),
        "missing_by_item": dict(sorted(Counter(keys[key] for key in missing).items())),
        "missing_keys": missing,
    }


def audit(inventory=None):
    doc = read("docs/paridade-instalacao-cakephp.md")
    rows = re.findall(r"^\| (IP-\d{2}) \| ([^|]+) \|", doc, re.M)
    if len(rows) != 44 or {item for item, _ in rows} != ITEMS:
        raise ValueError("roteiro deve ter exatamente IP-01 a IP-44")
    statuses = {item: status.strip() for item, status in rows}
    if set(statuses.values()) - {"Verificado", "Em andamento", "Conferir", "Implementar"}:
        raise ValueError("status desconhecido")
    index = json.loads(read("docs/evidencias-instalacao.json"))
    if index["version"] != 1:
        raise ValueError("versão de índice desconhecida")
    known = set()
    summary = Counter()
    for entry in index["entries"]:
        item, capability = entry["item"], entry["capability"]
        key = (item, capability)
        if item not in ITEMS or key in known:
            raise ValueError(f"ID/capacidade inválida: {key}")
        known.add(key)
        for field in ("upstream", "command", "limitation", "kind"):
            if not isinstance(entry[field], str) or not entry[field].strip():
                raise ValueError(f"{key}: {field} vazio")
        if not entry["paths"]:
            raise ValueError(f"{key}: sem arquivos")
        for file in entry["paths"]:
            p = (ROOT / file).resolve()
            if not p.is_relative_to(ROOT) or not p.is_file():
                raise ValueError(f"{key}: arquivo inválido: {file}")
        status = entry["status"]
        if status not in {"pendente", "parcial", "verificado"}:
            raise ValueError(f"{key}: status inválido")
        if status != "pendente":
            commit, run = entry["commit"], entry["run"]
            if not re.fullmatch(r"[0-9a-f]{40}", commit or "") or not isinstance(run, int) or run <= 0:
                raise ValueError(f"{key}: evidência executada sem commit/run")
            git("merge-base", "--is-ancestor", commit, "HEAD")
            for file in entry["paths"]:
                git("cat-file", "-e", f"{commit}:{file}")
        if status == "verificado" and entry["kind"] not in {"comparacao", "equivalente-documentado"}:
            raise ValueError(f"{key}: regressão Go não é aceite integral")
        summary[status] += 1
    report = {
        "revision": git("rev-parse", "HEAD"),
        "roadmap": dict(Counter(statuses.values())),
        "indexed_capabilities": dict(summary),
        "indexed_items": sorted({item for item, _ in known}),
        "items_without_structured_evidence": sorted(ITEMS - {item for item, _ in known}),
        "open_items": sorted(item for item, status in statuses.items() if status != "Verificado"),
    }
    if inventory is not None:
        report["inventory_coverage"] = coverage(inventory, index["entries"])
    return report

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--require-complete", action="store_true")
    parser.add_argument("--inventory", type=Path, help="JSON produzido por inventariar-cake-standard.py")
    args = parser.parse_args()
    inventory = json.loads(args.inventory.read_text(encoding="utf-8")) if args.inventory else None
    report = audit(inventory)
    content = json.dumps(report, ensure_ascii=False, indent=2) + "\n"
    if args.output:
        # Evita imprimir milhares de chaves no log do CI.
        brief = {**report}
        if "inventory_coverage" in brief:
            brief["inventory_coverage"] = {k: v for k, v in brief["inventory_coverage"].items() if k != "missing_keys"}
        print(json.dumps(brief, ensure_ascii=False, indent=2))
    else:
        print(content, end="")
    if args.output:
        args.output.write_text(content, encoding="utf-8")
    if args.require_complete:
        gaps = report.get("inventory_coverage")
        if gaps is None or gaps["missing"] or report["open_items"] or report["items_without_structured_evidence"]:
            print("Aceite integral bloqueado: inventário ausente, lacunas de evidência ou frentes abertas.", file=sys.stderr)
            return 1
    return 0

if __name__ == "__main__":
    sys.exit(main())
