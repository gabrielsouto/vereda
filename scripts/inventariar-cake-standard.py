"""Inventaria uma instalação do CakePHP montada com o lock da referência."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess


REFERENCE = Path(__file__).resolve().parents[1] / "reference" / "cake-standard"

# Mapeamento por superfície upstream. O prefixo mais específico tem precedência.
CORE = {
    "Cache": "IP-28", "Collection": "IP-33", "Command": "IP-03",
    "Console": "IP-03", "Container": "IP-35", "Controller": "IP-08",
    "Core": "IP-35", "Database": "IP-18", "Database/Driver": "IP-17",
    "Database/Expression": "IP-19", "Database/Query": "IP-19",
    "Datasource": "IP-18", "Error": "IP-16", "Event": "IP-35", "Form": "IP-24",
    "Http": "IP-09", "Http/Client": "IP-12", "Http/Middleware": "IP-10",
    "Http/Session": "IP-11", "I18n": "IP-32", "Lock": "IP-29", "Log": "IP-30",
    "Mailer": "IP-31", "Network": "IP-12", "ORM": "IP-20",
    "ORM/Association": "IP-21", "ORM/Behavior": "IP-23", "ORM/RulesChecker.php": "IP-24",
    "Routing": "IP-07", "TestSuite": "IP-40", "Utility": "IP-34",
    "Validation": "IP-24", "View": "IP-13", "View/Helper": "IP-14",
    "functions.php": "IP-34",
}
PACKAGES = {
    "cakephp/bake": "IP-36", "cakephp/cakephp-codesniffer": "IP-41",
    "cakephp/chronos": "IP-32", "cakephp/debug_kit": "IP-39",
    "cakephp/migrations": "IP-26", "cakephp/plugin-installer": "IP-05",
    "cakephp/twig-view": "IP-15", "mobiledetect/mobiledetectlib": "IP-09",
    "josegonzalez/dotenv": "IP-02", "phpunit/phpunit": "IP-40",
}
CLI = {
    "bake": "IP-36", "bake behavior": "IP-37", "bake cell": "IP-37",
    "bake command": "IP-37", "bake command_helper": "IP-37", "bake component": "IP-37",
    "bake enum": "IP-37", "bake form": "IP-37", "bake helper": "IP-37",
    "bake mailer": "IP-37", "bake middleware": "IP-37", "bake migration": "IP-37",
    "bake migration_diff": "IP-37", "bake migration_snapshot": "IP-37", "bake plugin": "IP-37",
    "bake seed": "IP-37", "bake test": "IP-37",
    "benchmark": "IP-03", "cache": "IP-04", "completion": "IP-03", "counter_cache": "IP-03",
    "i18n": "IP-04", "migrations": "IP-26", "plugin": "IP-05", "plugin assets": "IP-06",
    "routes": "IP-04", "schema_cache": "IP-04", "seeds": "IP-27", "server": "IP-03",
    "twig-view": "IP-15", "version": "IP-03",
}

# Usa a árvore sintática em vez de carregar classes que dependem de extensões
# opcionais, como Redis e Memcached. Cada membro fica no arquivo que o declara.
PHP_SYMBOLS = r'''<?php
require 'vendor/autoload.php';
$parser = (new PhpParser\ParserFactory())->createForNewestSupportedVersion();
$traverser = new PhpParser\NodeTraverser(new PhpParser\NodeVisitor\NameResolver());
$finder = new PhpParser\NodeFinder();
$files = json_decode(stream_get_contents(STDIN), true, flags: JSON_THROW_ON_ERROR);
$visible = static function ($node): bool {
    return !preg_match('/@internal\b/', $node->getDocComment()?->getText() ?? '');
};
$report = [];
foreach ($files as $file) {
    $nodes = $traverser->traverse($parser->parse(file_get_contents($file)));
    $api = [];
    foreach ($finder->findInstanceOf($nodes, PhpParser\Node\Stmt\ClassLike::class) as $type) {
        if ($type->name === null || !$visible($type)) {
            continue;
        }
        $name = $type->namespacedName->toString();
        $api[] = $name;
        foreach ($type->stmts as $member) {
            if (!$visible($member)) {
                continue;
            }
            if ($member instanceof PhpParser\Node\Stmt\ClassMethod && !$member->isPrivate()) {
                $api[] = ($member->isProtected() ? 'protected ' : '') . $name . '::' . $member->name . '()';
            } elseif ($member instanceof PhpParser\Node\Stmt\Property && !$member->isPrivate()) {
                foreach ($member->props as $prop) {
                    $api[] = ($member->isProtected() ? 'protected ' : '') . $name . '::$' . $prop->name;
                }
            } elseif ($member instanceof PhpParser\Node\Stmt\ClassConst && !$member->isPrivate()) {
                foreach ($member->consts as $const) {
                    $api[] = ($member->isProtected() ? 'protected ' : '') . $name . '::' . $const->name;
                }
            } elseif ($member instanceof PhpParser\Node\Stmt\EnumCase) {
                $api[] = $name . '::' . $member->name;
            }
        }
    }
    foreach ($finder->findInstanceOf($nodes, PhpParser\Node\Stmt\Function_::class) as $function) {
        if ($visible($function)) {
            $api[] = $function->namespacedName->toString() . '()';
        }
    }
    if ($api) {
        sort($api, SORT_STRING);
        $report[$file] = array_values(array_unique($api));
    }
}
echo json_encode($report, JSON_THROW_ON_ERROR);
'''


def prefix_item(name, routes, separator):
    """Exige mapeamento explícito para todo prefixo upstream novo."""
    while name not in routes:
        stem, sep, _ = name.rpartition(separator)
        if not sep:
            raise ValueError(f"Superfície sem item no roteiro: {name}")
        name = stem
    return routes[name]


def php(root, executable, args, *, debug=None, stdin=None):
    env = os.environ.copy()
    if debug is not None:
        env["DEBUG"] = str(debug).lower()
    return subprocess.run(
        [executable, *args], cwd=root, env=env, input=stdin, text=True, encoding="utf-8",
        check=True, stdout=subprocess.PIPE,
    ).stdout


def commands(root, executable, debug):
    raw = php(root, executable, ["bin/cake.php", "--help", "-v"], debug=debug)
    if f"(debug: {str(debug).lower()})" not in raw:
        raise ValueError("O bootstrap do CakePHP não aplicou o modo DEBUG solicitado")
    names = re.findall(r"^\s+- ([a-z][a-z0-9_-]*(?: [a-z0-9_-]+)*)\s*$", raw, re.M)
    if "version" not in names:
        raise ValueError("A ajuda do CakePHP não trouxe a lista de comandos esperada")
    def command_help(name):
        return name, {
            "item": prefix_item(name, CLI, " "),
            "ajuda": php(root, executable, ["bin/cake.php", *name.split(), "--help"], debug=debug).strip(),
        }

    with ThreadPoolExecutor(max_workers=4) as pool:
        return dict(pool.map(command_help, sorted(set(names))))


def package_sources(root):
    core = root / "vendor/cakephp/cakephp/src"
    for path in sorted(core.rglob("*.php")):
        relative = path.relative_to(core).as_posix()
        yield path, prefix_item(relative, CORE, "/")
    for package, item in PACKAGES.items():
        package_root = root / "vendor" / package
        metadata = json.loads((package_root / "composer.json").read_text(encoding="utf-8"))
        autoload = metadata.get("autoload", {})
        directories = {"src"}
        for namespace_paths in autoload.get("psr-4", {}).values():
            directories.update(namespace_paths if isinstance(namespace_paths, list) else [namespace_paths])
        paths = {path for directory in directories for path in (package_root / directory).rglob("*.php")}
        paths.update(package_root / file for file in autoload.get("files", []) if file.endswith(".php"))
        for path in sorted(paths):
            yield path, item


def scaffold(path):
    name = path.as_posix()
    for prefix, item in (
        ("src/Middleware/", "IP-10"), ("src/Controller/", "IP-08"),
        ("src/View/", "IP-13"), ("config/plugins.php", "IP-05"),
        ("config/routes.php", "IP-07"), ("config/schema/", "IP-01"),
        ("config/", "IP-02"), ("tests/", "IP-40"), ("phpcs.xml", "IP-41"),
    ):
        if name.startswith(prefix):
            return item
    return "IP-01"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("instalacao", type=Path, help="Raiz da instalação limpa do CakePHP")
    parser.add_argument("saida", type=Path, help="Caminho do relatório JSON")
    parser.add_argument("--php", default="php", help="Executável PHP")
    parser.add_argument("--producao", type=Path, required=True, help="Segunda instalação com composer install --no-dev")
    args = parser.parse_args()
    root = args.instalacao.resolve()
    production = args.producao.resolve()
    for installation in (root, production):
        for name in ("composer.lock", "composer.json"):
            if (installation / name).read_bytes() != (REFERENCE / name).read_bytes():
                parser.error(f"{installation / name} difere da referência congelada")
    locked = json.loads((REFERENCE / "composer.lock").read_text(encoding="utf-8"))
    packages = {mode: {p["name"]: p["version"] for p in locked[mode]} for mode in ("packages", "packages-dev")}
    for installation, dev in ((root, True), (production, False)):
        installed = json.loads((installation / "vendor/composer/installed.json").read_text(encoding="utf-8"))
        if installed["dev"] != dev:
            parser.error(f"{installation} precisa estar instalada com dev={str(dev).lower()}")
        expected = packages["packages"] | (packages["packages-dev"] if dev else {})
        actual = {p["name"]: p["version"] for p in installed["packages"]}
        if actual != expected:
            parser.error(f"{installation} contém dependências diferentes das versões fixadas")

    sources = {path.relative_to(root).as_posix(): item for path, item in package_sources(root)}
    symbols = json.loads(php(root, args.php, ["-r", PHP_SYMBOLS.removeprefix("<?php\n")], stdin=json.dumps(list(sources))))
    assets = {}
    for file in sorted(root.rglob("*")):
        path = file.relative_to(root)
        if not file.is_file() or path.parts[0] in {"vendor", "logs", "tmp", ".git"} or path.as_posix() == "config/app_local.php":
            continue
        assets[path.as_posix()] = {"item": scaffold(path), "sha256": hashlib.sha256(file.read_bytes()).hexdigest()}
    report = {
        "composer": packages,
        "esqueleto": assets,
        "comandos": {"dev": commands(root, args.php, True), "producao": commands(production, args.php, False)},
        "api": {file: {"item": item, "simbolos": symbols[file]} for file, item in sources.items() if symbols.get(file)},
    }
    args.saida.write_text(json.dumps(report, ensure_ascii=False, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print(f"{len(assets)} arquivos do esqueleto e {len(report['api'])} arquivos com API pública ou extensão.")
    print(", ".join(f"{len(entries)} comandos em {mode}" for mode, entries in report["comandos"].items()))


if __name__ == "__main__":
    main()
