"""Instala um commit do Vereda via proxy de módulos e audita o roteiro."""

import argparse
from collections import Counter
from datetime import datetime, timezone
from io import BytesIO
import json
import os
from pathlib import Path
from posixpath import normpath
import re
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory
import zipfile


ROOT = Path(__file__).resolve().parent.parent
MODULE = "github.com/gabrielsouto/vereda"


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT)


def sections(markdown):
    headings = list(re.finditer(r"^#{1,6} (.+)$", markdown, re.MULTILINE))
    for i, heading in enumerate(headings):
        end = headings[i + 1].start() if i + 1 < len(headings) else len(markdown)
        fragment = re.sub(r"[^\w\s-]", "", heading[1].lower()).replace(" ", "-")
        yield fragment, markdown[heading.end():end]


def audit(revision):
    def read(name):
        return git("show", f"{revision}:docs/{name}").decode("utf-8")

    roadmap, matrix = read("roteiro-vereda.md"), read("paridade-cakephp.md")
    evidence = dict(sections(matrix))
    tracked = set(git("ls-tree", "-rtz", "--name-only", revision).decode().split("\0"))
    rows = re.findall(r"^\| (\d\d) \| (.+)$", roadmap, re.MULTILINE)
    if [number for number, _ in rows] != [f"{i:02}" for i in range(1, 39)]:
        raise ValueError("o roteiro deve conter os IDs 01 a 38 em ordem")
    accepted = set()
    for number, row in rows:
        if number == "38" and row.endswith("| Pendente |"):
            continue
        match = re.search(r"Concluída · `([0-9a-f]+)` · \[evidência\]\(paridade-cakephp\.md#([^)]*)\) \|$", row)
        if match is None:
            raise ValueError(f"entrega {number} sem commit ou evidência")
        commit, anchor = match.groups()
        git("merge-base", "--is-ancestor", commit, revision)
        if not evidence.get(anchor, "").strip():
            raise ValueError(f"entrega {number} sem seção de evidência #{anchor}")
        for link in re.findall(r"\]\((\.\./[^)#]+)(?:#[^)]*)?\)", evidence[anchor]):
            target = normpath("docs/" + link)
            if target not in tracked:
                raise ValueError(f"entrega {number} aponta para arquivo ausente: {target}")
        accepted.add(number)
    inventory = roadmap.split("## Rastreabilidade do inventário", 1)[1]
    names = Counter()
    for name, ids in re.findall(r"^\| ([^|]+?) \| (\d\d(?:, \d\d)*) \|$", inventory, re.MULTILINE):
        names[name] += 1
        if not set(ids.split(", ")) <= accepted | {"38"}:
            raise ValueError(f"referência de entrega inválida em {name}")
        if not re.search(r"^\| " + re.escape(name) + r" \| .+ \|$", matrix, re.MULTILINE):
            raise ValueError(f"{name} ausente da matriz de paridade")
    core = sum(name.startswith("`Cake\\") for name in names)
    if core != 24 or len(names) != 33 or set(names.values()) != {1}:
        raise ValueError("esperava 24 componentes e nove projetos sem duplicação")
    print(f"Auditoria: {len(accepted)} entregas com commit e evidência, 24 componentes e nove projetos.", flush=True)


def module_proxy(directory, revision):
    commit = git("rev-parse", f"{revision}^{{commit}}").decode().strip()
    instant = datetime.fromtimestamp(int(git("show", "-s", "--format=%ct", commit)), timezone.utc)
    version = f"v0.0.0-{instant:%Y%m%d%H%M%S}-{commit[:12]}"
    metadata = directory / MODULE / "@v"
    metadata.mkdir(parents=True)
    info = json.dumps({"Version": version, "Time": instant.isoformat()})
    (metadata / f"{version}.info").write_text(info, encoding="utf-8")
    # go install também consulta @latest para verificar a depreciação do módulo.
    (metadata.parent / "@latest").write_text(info, encoding="utf-8")
    # O protocolo lista tags aqui. A pseudoversão é consultada pelo nome exato.
    (metadata / "list").write_bytes(b"")
    with zipfile.ZipFile(BytesIO(git("archive", "--format=zip", commit))) as tree:
        paths = [file.filename for file in tree.infolist() if not file.is_dir()]
        submodules = tuple(name.removesuffix("go.mod") for name in paths if name.endswith("/go.mod"))
        (metadata / f"{version}.mod").write_bytes(tree.read("go.mod"))
        with zipfile.ZipFile(metadata / f"{version}.zip", "w", zipfile.ZIP_DEFLATED) as archive:
            for name in paths:
                if not name.startswith(submodules) and "vendor" not in name.split("/"):
                    archive.writestr(f"{MODULE}@{version}/{name}", tree.read(name))
    return version


def verify(directory, revision, cake=None, php_args=()):
    proxy = directory / "proxy"
    version = module_proxy(proxy, revision)
    app = directory / "consumer"
    shutil.copytree(ROOT / "testdata" / "compatibility", app)
    (app / "go.mod").write_text(
        f"module example.com/vereda-compatibility\n\ngo 1.26.0\n\nrequire (\n"
        f"    {MODULE} {version}\n    modernc.org/sqlite v1.63.0\n)\n",
        encoding="utf-8",
    )
    env = dict(os.environ, GOWORK="off", GOPROXY=f"{proxy.as_uri()},https://proxy.golang.org",
               GONOPROXY="none", GONOSUMDB=MODULE, GOSUMDB="sum.golang.org",
               GOMODCACHE=str(directory / "modcache"), GOBIN=str(directory / "bin"))

    def run(*command, cwd=app, capture=False):
        return subprocess.run(command, check=True, cwd=cwd, env=env, text=True,
                              stdout=subprocess.PIPE if capture else None).stdout

    print(f"Validando {MODULE}@{version} com cache de módulos novo.", flush=True)
    run("go", "mod", "tidy")
    module = json.loads(run("go", "list", "-m", "-json", MODULE, capture=True))
    if module.get("Version") != version or module.get("Replace") or not Path(module["Dir"]).is_relative_to(env["GOMODCACHE"]):
        raise ValueError("o consumidor deve resolver a versão no cache de módulos, sem replace")
    run("go", "test", "-count=1", "-v", "./...")
    run("go", "vet", "./...")
    run("go", "install", f"{MODULE}/cmd/vereda@{version}")
    binary = Path(env["GOBIN"]) / ("vereda.exe" if os.name == "nt" else "vereda")
    info = run("go", "version", "-m", str(binary), capture=True)
    if f"\tmod\t{MODULE}\t{version}\t" not in info:
        raise ValueError("o binário foi compilado com outra versão do módulo")
    if run(str(binary), "version", capture=True).strip() != version:
        raise ValueError("version no gerador deve mostrar a versão compilada")
    project = directory / "generated"
    run(str(binary), "bake", "project", str(project), "--module", "example.com/demo")
    # Seleciona explicitamente a versão em ensaio antes de resolver os imports.
    run("go", "mod", "edit", f"-require={MODULE}@{version}", cwd=project)
    run("go", "mod", "tidy", cwd=project)
    generated_module = json.loads(run("go", "list", "-m", "-json", MODULE, cwd=project, capture=True))
    if generated_module.get("Version") != version or generated_module.get("Replace") or generated_module["Dir"] != module["Dir"]:
        raise ValueError("o projeto gerado deve resolver o mesmo módulo versionado, sem replace")
    run("go", "tool", "vereda", "check", cwd=project)
    run("go", "run", "./cmd/demo", "hello", cwd=project)
    output = run("go", "run", "./cmd/demo", "version", cwd=project, capture=True)
    if output.strip() != version:
        raise ValueError("version na aplicação gerada deve mostrar a versão da dependência")
    if cake is not None:
        comparator = str(Path(generated_module["Dir"]) / "scripts" / "comparar-artigos.py")
        checks = ["--console-aplicacao", "--traducoes-registro", "--views-padrao", "--schemas-padrao", "--protecao-formulario", "--configuracao-logs", "--configuracao-cache",
                  "--configuracao-email", "--configuracao-bancos", "--configuracao-locale"]
        if env.get("VEREDA_POSTGRES_TEST_DSN"):
            checks.append("--postgres-padrao")
        extra = tuple(f"--console-php-arg={arg}" for arg in php_args)
        run(sys.executable, comparator, "--dotenv", "--console-cake", str(cake), cwd=project)
        for check in checks:
            run(sys.executable, comparator, check, str(project), "--console-cake", str(cake), *extra, cwd=project)
        for motor in ("database", "file", "cache", "custom"):
            run(sys.executable, comparator, "--sessao-padrao", str(project), "--console-cake", str(cake), "--motor-sessao", motor, *extra, cwd=project)
    print(f"Compatibilidade confirmada para {version}.", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--revision", default="HEAD", help="commit do Vereda a empacotar e auditar")
    parser.add_argument("--audit-only", action="store_true", help="valida apenas a rastreabilidade no Git e na matriz")
    parser.add_argument("--console-cake", type=Path, help="instalação limpa para comparar views, schemas e sessões do projeto gerado")
    parser.add_argument("--console-php-arg", action="append", default=[], help="Argumento adicional do PHP usado nas comparações")
    args = parser.parse_args()
    revision = git("rev-parse", f"{args.revision}^{{commit}}").decode().strip()
    audit(revision)
    if args.audit_only:
        return
    with TemporaryDirectory(prefix="vereda-compatible-", ignore_cleanup_errors=True) as directory:
        temp = Path(directory).resolve()
        if temp.is_relative_to(ROOT):
            raise ValueError("TMP deve ficar fora do repositório")
        verify(temp, revision, args.console_cake.resolve() if args.console_cake else None, args.console_php_arg)


if __name__ == "__main__":
    main()
