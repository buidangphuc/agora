#!/usr/bin/env python3
"""repo_doctor — static cross-repo drift checker for this polyrepo.

Catches the coherence gaps NO existing gate covers: a unit of units.yaml that
drifted out of the compose stack, the cluster manifests, the database list or the
AGENTS.md §2 port table, port collisions, a host port that two compose services publish, and services
missing the codegen/FEATURES wiring. Pure filesystem + text, no Go/buf/docker needed, so it runs anywhere
with PyYAML and in CI.

It also holds the workspace to units.yaml (ADR-0020): every unit has a place in the
map and a directory, every directory is mapped, and every synchronous call between
units is declared. It fails on a .proto outside the contract source and on codegen
that reads its input anywhere else (ADR-0021).

It is deliberately NARROW. Dynamic drift (spec↔e2e, contract breaking, build) is
owned by existing gates — the repo-doctor SKILL orchestrates those; this script
only does what a grep-and-cross-reference can do deterministically.

Usage:
  python tools/asdlc/repo_doctor.py            # check the workspace at CWD
  python tools/asdlc/repo_doctor.py --root .   # explicit root
Exit: 0 = no ERRORs (WARNs allowed), 1 = at least one ERROR (drift that breaks runtime).
"""

import argparse
import json
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
try:
    import units
    import yaml
except ImportError:
    units = yaml = None

COMPOSE = "infra/compose/services.yaml"
AGENTS = "AGENTS.md"
CONTEXTS = "units.yaml"
OUTSIDE_IMPORT = re.compile(r"""["'](?:\.\./)+(contracts/[\w-]+)/""")

errors: list[str] = []
warns: list[str] = []


def err(msg: str) -> None:
    errors.append(msg)


def warn(msg: str) -> None:
    warns.append(msg)


def load(root: Path, name: str) -> str:
    p = root / name
    return p.read_text(encoding="utf-8") if p.exists() else ""


def agents_table(text: str) -> dict[str, list[str]]:
    """Map unit name -> the ports its §2 row mentions, the declared one last."""
    rows: dict[str, list[str]] = {}
    for m in re.finditer(r"(?m)^\|\s*\*\*([a-z0-9]+(?:-[a-z0-9]+)*)\*\*\s*\|", text):
        name = m.group(1)
        line = text[m.start() : text.find("\n", m.start())]
        # The port lives in the LAST column; earlier ':port' mentions in the
        # description (e.g. identity's JWKS :50063) must not win over :50053.
        ports = re.findall(r":(\d{2,5})", line)
        rows[name] = ports
    return rows


ENV_ROW = re.compile(r"^\|\s*`([A-Z][A-Z0-9_]{2,})`\s*\|", re.M)
SRC_EXT = {".go", ".py", ".ts", ".tsx", ".js", ".mjs", ".sh", ".yaml", ".yml", ".mk"}
SKIP_DIRS = {"node_modules", ".git", ".next", ".venv", ".uv-cache", "generated", "vendor"}


def shared_packages(sd: Path, packages: Path) -> list[Path]:
    """The shared web packages a frontend app depends on: their code runs in the app."""
    manifest = sd / "package.json"
    if not manifest.exists():
        return []
    wanted = json.loads(manifest.read_text(encoding="utf-8")).get("dependencies") or {}
    return [
        p.parent
        for p in sorted(packages.glob("*/package.json"))
        if json.loads(p.read_text(encoding="utf-8")).get("name") in wanted
    ]


def check_documented_env(sd: Path, name: str, packages: Path) -> None:
    """An env var documented in a directory README table must be referenced by
    that directory's code/config or by a shared package it depends on (README files
    excluded); otherwise the doc lies."""
    readme = sd / "README.md"
    if not readme.exists():
        return
    documented = set(ENV_ROW.findall(readme.read_text(encoding="utf-8")))
    if not documented:
        return
    corpus = []
    for base, f in ((d, f) for d in [sd, *shared_packages(sd, packages)] for f in d.rglob("*")):
        if not f.is_file() or any(part in SKIP_DIRS for part in f.relative_to(base).parts):
            continue
        if f.suffix.lower() == ".md":
            continue
        if f.suffix in SRC_EXT or f.name in {"Makefile", "Dockerfile", ".env.example"}:
            try:
                corpus.append(f.read_text(encoding="utf-8", errors="ignore"))
            except OSError:
                pass
    text = "\n".join(corpus)
    for var in sorted(documented):
        # pydantic-settings reads env names case-insensitively from lower-case
        # class fields, so a field declaration counts as a reference.
        field = re.compile(rf"^[ \t]+{var.lower()}[ \t]*:", re.M)
        if var not in text and not field.search(text):
            err(f"{name}: README.md documents env var {var} but no code/config references it (stale doc).")


CODE_EXT = {".go", ".py", ".ts", ".tsx", ".js", ".mjs"}
TEST_FILE = re.compile(r"(_test\.go|\.(test|spec)\.(ts|tsx|js|mjs))$|^test_.*\.py$")
ADDRESS_KEY = re.compile(r"_(ADDR|URL)$")
UPSTREAM_KEY = re.compile(r"^UPSTREAM_[A-Z0-9_]+_ADDR$")
CODE_ADDR = re.compile(r"\b[A-Z][A-Z0-9_]*_ADDR\b")
CODE_DEFAULT = re.compile(
    r"\b([A-Z][A-Z0-9_]*_(?:ADDR|URL))\b[\"']?\s*[:=,][^\"'\n]*\s*(?:default=)?[\"']([^\"'\n]*)[\"']"
)
BIND_ADDRESS = re.compile(r":\d+")
DATABASE = re.compile(r"/([a-z0-9_]+_db)(?=[?]|$)")
HOST = re.compile(r"(?<![A-Za-z0-9.-])([a-z0-9][a-z0-9-]*)(?=:\d)|//([a-z0-9][a-z0-9-]*)")


def web_sources(folder: Path) -> dict[Path, str]:
    """The code of a web folder that ends up in an image, without tests and generated code."""
    skipped = {"node_modules", ".next", "generated", "tests", "stories"}
    return {
        f: f.read_text(encoding="utf-8")
        for f in sorted(folder.rglob("*.ts*"))
        if f.suffix in (".ts", ".tsx") and not skipped & set(f.relative_to(folder).parts) and not re.search(r"\.(test|stories)\.", f.name)
    }


def check_images_get_contract_files(m: "units.UnitMap") -> None:
    """An app image is built from an allow-list, so a contracts folder that its code imports must be copied."""
    packages = m.root / m.path("web")
    for unit in m.units.values():
        app = m.root / unit.path
        if unit.kind != "web" or not (app / "Dockerfile").exists():
            continue
        shared = shared_packages(app, packages)
        texts = [*web_sources(app).values(), *(t for folder in shared for t in web_sources(folder).values())]
        wanted = {d for f in web_sources(app).values() for d in OUTSIDE_IMPORT.findall(f)}
        for folder in shared:
            name = json.loads((folder / "package.json").read_text(encoding="utf-8"))["name"]
            for file, text in web_sources(folder).items():
                if any(re.search(rf"[\"']{re.escape(name)}/{re.escape(file.stem)}[\"']", t) for t in texts):
                    wanted.update(OUTSIDE_IMPORT.findall(text))
        build = (app / "Dockerfile").read_text(encoding="utf-8").split("npm run build")[0]
        allowed = load(app, "Dockerfile.dockerignore").split()
        for folder in sorted(wanted):
            if f"COPY {folder} " not in build or f"!{folder}" not in allowed:
                err(f"{unit.path}: the code imports {folder}, but its Dockerfile or Dockerfile.dockerignore does not take it")


def code_text(sd: Path) -> str:
    chunks = []
    for f in sorted(sd.rglob("*")):
        parts = f.relative_to(sd).parts
        if f.suffix not in CODE_EXT or TEST_FILE.search(f.name) or not f.is_file():
            continue
        if any(part in SKIP_DIRS or part in {"tests", "_pb"} for part in parts):
            continue
        chunks.append(f.read_text(encoding="utf-8", errors="ignore"))
    return "\n".join(chunks)


def check_one_proto_source(m: "units.UnitMap") -> None:
    proto = m.path("proto")
    source = m.root / proto
    for f in m.files("*.proto"):
        if source not in f.parents:
            err(f"{f.relative_to(m.root)} is a second copy of the contract: {proto} is the only source (ADR-0021).")
    for f in m.files("buf.gen*.yaml"):
        if f.is_relative_to(m.root / m.path("contracts")):
            continue
        inputs = (yaml.safe_load(f.read_text(encoding="utf-8")) or {}).get("inputs") or []
        folders = [(f.parent / str(i.get("directory", ""))).resolve() for i in inputs]
        if not folders or any(folder != source for folder in folders):
            err(f"{f.relative_to(m.root)} must read its input from {proto} and nowhere else (ADR-0021).")


def build_folder(service: dict) -> str | None:
    build = service.get("build")
    if not build:
        return None
    if not isinstance(build, dict):
        build = {"context": build}
    args = build.get("args") or {}
    if isinstance(args, list):
        args = dict(entry.partition("=")[::2] for entry in args)
    if args.get("UNIT"):
        return str(args["UNIT"])
    context = Path(build.get("context") or ".")
    dockerfile = Path(build.get("dockerfile") or "Dockerfile")
    return (dockerfile.parent if context == Path(".") else context).as_posix()


def image_name(service: dict) -> str:
    return str(service.get("image") or "").split(":")[0]


def migration_folder(service: dict) -> str | None:
    folder, command = build_folder(service), service.get("command")
    if not folder or not folder.endswith("/migrations"):
        return None
    return f"{folder}/{command if isinstance(command, str) else ' '.join(command or [])}"


def compose_unit(key: str, service: dict, m: "units.UnitMap") -> "units.Unit | None":
    folder = build_folder(service)
    if sql := migration_folder(service):
        return next((u for u in m.units.values() if u.migrations == sql), None)
    return m.by_path(folder) if folder else m.by_image(image_name(service)) or m.by_name(key)


def service_ports(service: dict) -> set[int]:
    values = [v for k, v in compose_env(service).items() if k.endswith("_PORT")]
    for port in (*(service.get("ports") or []), *(service.get("expose") or [])):
        values.append(str(port.get("target") if isinstance(port, dict) else port).rsplit(":", 1)[-1])
    return {int(v) for v in values if v.isdigit()}


def compose_env(service: dict) -> dict[str, str]:
    env = service.get("environment") or {}
    if isinstance(env, list):
        env = dict(entry.partition("=")[::2] for entry in env)
    return {k: "" if v is None else str(v) for k, v in env.items()}


def named_units(value: str, hosts: dict[str, str]) -> set[str]:
    return {hosts[h] for h in map("".join, HOST.findall(value)) if h in hosts}


def check_ai_code(text: str, ai: "units.Unit", hosts: dict[str, str]) -> None:
    declared = {env for envs in ai.calls.values() for env in envs}
    defaults: dict[str, set[str]] = {}
    for name, value in CODE_DEFAULT.findall(text):
        defaults.setdefault(name, set()).add(value)

    reported = set()
    for name, values in sorted(defaults.items()):
        callees = set().union(*(named_units(value, hosts) for value in values)) - {ai.id}
        for callee in sorted(callees):
            if callee not in ai.calls:
                reported.add(name)
                err(f"{ai.id} code calls {callee} (default of {name}) but {CONTEXTS} does not declare it (ADR-0020).")

    for name in sorted(set(CODE_ADDR.findall(text)) - declared - reported):
        values = defaults.get(name)
        if values and all(BIND_ADDRESS.fullmatch(value) for value in values):
            continue
        err(f"{ai.id} code reads {name}, which no {ai.id} call in {CONTEXTS} declares (ADR-0020).")


def check_calls(services: dict[str, dict], m: "units.UnitMap") -> None:
    owners = {key: unit.id for key, svc in services.items() if (unit := compose_unit(key, svc, m))}
    hosts = {u.id: u.id for u in m.units.values()}
    for key, owner in owners.items():
        hosts[key] = owner
        hosts[services[key].get("container_name") or key] = owner

    used: set[tuple[str, str]] = set()
    for key, caller in owners.items():
        for name, value in compose_env(services[key]).items():
            if not ADDRESS_KEY.search(name):
                continue
            callees = named_units(value, hosts) - {caller}
            if UPSTREAM_KEY.match(name) and value.strip() and not callees:
                err(f"{key} in {COMPOSE} sets {name}={value}, which names no other unit of {CONTEXTS}.")
            for callee in sorted(callees):
                used.add((caller, callee))
                if callee not in m.units[caller].calls:
                    err(
                        f"{caller} calls {callee} ({name} on {key} in {COMPOSE}) but {CONTEXTS} "
                        "does not declare it: declare the call or remove it (ADR-0020)."
                    )

    ai = m.unit("ai")
    check_ai_code(code_text(m.root / ai.path), ai, hosts)

    for unit in m.units.values():
        idle = {callee: envs for callee, envs in unit.calls.items() if (unit.id, callee) not in used}
        code = code_text(m.root / unit.path) if idle else ""
        for callee, envs in idle.items():
            if not any(re.search(rf"\b{re.escape(env)}\b", code) for env in envs):
                warn(
                    f"{CONTEXTS} declares {unit.id} -> {callee} ({', '.join(envs)}) but neither {COMPOSE} "
                    f"nor {unit.path}/ code uses it."
                )


def check_compose_matches_map(services: dict[str, dict], m: "units.UnitMap") -> None:
    ports: dict[str, set[int]] = {}
    databases: dict[str, set[str]] = {}
    for key, svc in services.items():
        unit = compose_unit(key, svc, m)
        folder = migration_folder(svc) or build_folder(svc)
        if folder and not unit and not any(folder.startswith(u.path + "/") for u in m.units.values()):
            err(f"{key} in {COMPOSE} builds from {folder}/, which is not a unit of {CONTEXTS}.")
        if unit is None:
            continue
        images = [f"agora-{m.context(unit)}-migrations"] if migration_folder(svc) else unit.images
        if svc.get("build") and image_name(svc) not in images:
            err(f"{key} in {COMPOSE} builds image {image_name(svc)}, but {CONTEXTS} gives {unit.id} {images}.")
        ports.setdefault(unit.id, set()).update(service_ports(svc))
        found = DATABASE.search(compose_env(svc).get("DATABASE_URL", ""))
        if found:
            databases.setdefault(unit.id, set()).add(found.group(1))
    for unit in m.of_kind(*units.SERVICE_KINDS):
        if unit.name not in services:
            err(f"{unit.path}/ exists but has no service {unit.name} in {COMPOSE} — it won't run in the stack.")
        elif unit.port and unit.port not in ports.get(unit.id, set()):
            err(f"{CONTEXTS} gives {unit.id} port {unit.port}, but {COMPOSE} sets {sorted(ports.get(unit.id, []))}.")
        used = databases.get(unit.id, set())
        if used != ({unit.db} if unit.db else set()):
            err(f"{CONTEXTS} gives {unit.id} database {unit.db}, but {COMPOSE} uses {sorted(used)}.")


COMPOSE_VAR = re.compile(r"\$\{\w+(?::?-([^}]*))?\}")


def published_ports(service: dict) -> set[tuple[int, str]]:
    found = set()
    for port in service.get("ports") or []:
        if isinstance(port, dict):
            published, protocol = str(port.get("published") or ""), str(port.get("protocol") or "tcp")
        else:
            mapping, _, protocol = COMPOSE_VAR.sub(lambda v: v[1] or "", str(port)).partition("/")
            published = mapping.split(":")[-2] if ":" in mapping else ""
        first, _, last = COMPOSE_VAR.sub(lambda v: v[1] or "", published).partition("-")
        if first.isdigit():
            found |= {(n, protocol or "tcp") for n in range(int(first), int(last or first) + 1)}
    return found


def check_host_ports(m: "units.UnitMap") -> None:
    overlays = sorted((m.root / m.path("e2e") / "compose").glob("*.yaml"))
    stack = sorted((m.root / m.path("compose")).glob("*.yaml"))
    owners: dict[tuple[int, str], dict[str, str]] = {}
    for path in (*stack, *overlays):
        services = (yaml.safe_load(path.read_text(encoding="utf-8")) or {}).get("services") or {}
        for name, service in services.items():
            for port in published_ports(service or {}):
                owners.setdefault(port, {}).setdefault(name, path.relative_to(m.root).as_posix())
    for (port, _), names in sorted(owners.items()):
        if len(names) > 1:
            err(f"host port {port} is published by {' and '.join(f'{n} ({f})' for n, f in sorted(names.items()))}.")


def check_database_list(m: "units.UnitMap") -> None:
    listed = {
        f"{name}_db"
        for script in m.root.joinpath(m.path("compose"), "postgres-init").glob("*.sh")
        for names in re.findall(r'(?m)^SERVICES="([^"]*)"', script.read_text(encoding="utf-8"))
        for name in names.split()
    }
    wanted = {u.db for u in m.units.values() if u.db}
    for db in sorted(wanted ^ listed):
        where = "postgres-init" if db in wanted else CONTEXTS
        err(f"database {db} is missing from {where}: the two lists must agree.")


def check_cluster_matches_map(m: "units.UnitMap") -> None:
    gitops = m.root / m.path("gitops")
    charts = {p.stem for p in (gitops / "services").glob("*.yaml")}
    manifests = "\n".join(p.read_text(encoding="utf-8") for p in sorted((gitops / "platform").rglob("*.yaml")))
    deployed = set(re.findall(r"(?m)^\s*(?:- )?image:\s*[\"']?(?:[^\s\"']*/)?([a-z0-9-]+)", manifests))
    for unit in m.of_kind(*units.SERVICE_KINDS):
        actual = "chart" if unit.name in charts else "manifest" if deployed & set(unit.images) else "none"
        if actual != unit.cluster:
            err(f"{CONTEXTS} gives {unit.id} cluster {unit.cluster}, but {m.path('gitops')} deploys it by {actual}.")
    for chart in sorted(charts - {u.name for u in m.of_kind(*units.SERVICE_KINDS)}):
        err(f"{m.path('gitops')}/services/{chart}.yaml belongs to no unit of {CONTEXTS}.")


def check_agents_table(agents: str, m: "units.UnitMap") -> None:
    table = agents_table(agents)
    names = {name for u in m.units.values() for name in (u.id, u.name, Path(u.path).name) if name}
    for unit in m.of_kind(*units.SERVICE_KINDS):
        row = next((n for n in (unit.id, unit.name) if n in table), None)
        if row is None:
            warn(f"{unit.path}/ exists but is missing from the AGENTS.md §2 port table (doc drift).")
        elif unit.port and table[row] and str(unit.port) not in table[row]:
            warn(f"AGENTS.md gives {row} port {table[row][-1]}, but {CONTEXTS} says {unit.port} (doc drift).")
    for name in table:
        if name not in names:
            warn(f"AGENTS.md documents {name}, which is not a unit of {CONTEXTS}.")
    seen: dict[str, str] = {}
    services = {name for u in m.of_kind(*units.SERVICE_KINDS) for name in (u.id, u.name)}
    for name, ports in table.items():
        if name not in services or not ports:
            continue
        if ports[-1] in seen:
            err(f"Port :{ports[-1]} is claimed by BOTH {seen[ports[-1]]} and {name} (collision).")
        seen.setdefault(ports[-1], name)


def check_go_wiring(m: "units.UnitMap") -> None:
    """The edge has no business capabilities, and a worker (cmd/consumer, no request-serving RPC) owns no
    user-facing ones, so FEATURES.yaml is not expected of them."""
    for unit in m.of_kind("go"):
        folder = m.root / unit.path
        serves = unit is not m.find("gateway") and not (folder / "cmd/consumer").exists()
        if serves and not (folder / "FEATURES.yaml").exists():
            warn(f"{unit.path}/ has no FEATURES.yaml — spec↔e2e gate can't track its capabilities.")
    if (m.root / m.path("proto") / "buf.gen.yaml").exists() and not (m.root / m.path("go-sdk") / "gen").exists():
        warn(f"{m.path('go-sdk')}/ has no gen/ — codegen not run (contract drift).")


def load_map(root: Path) -> "units.UnitMap | None":
    if units is None:
        err(f"PyYAML is not installed, so {CONTEXTS} was not checked: use the .venv of the e2e unit.")
        return None
    try:
        m = units.load(root)
    except units.UnitMapError as e:
        err(str(e))
        return None
    found = m.structure_errors() + m.path_errors()
    found += [f"{d}/ is not in {CONTEXTS}: every unit needs a bounded context (ADR-0020)." for d in m.stray_dirs()]
    specs = root / "openspec/specs"
    if specs.is_dir():
        found += [
            f"{CONTEXTS} maps spec {spec} to {u.id}, but openspec/specs/{spec}/ does not exist."
            for u in m.units.values()
            for spec in u.specs
            if not (specs / spec).is_dir()
        ]
    for message in found:
        err(message)
    return None if found else m


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", default=".")
    args = ap.parse_args()
    root = Path(args.root).resolve()

    compose = load(root, COMPOSE)
    agents = load(root, AGENTS)
    if not compose:
        err(f"{COMPOSE} not found at {root} — run from the workspace root.")
    if not agents:
        err(f"{AGENTS} not found at {root} — run from the workspace root.")
    if not errors and (m := load_map(root)):
        services = (yaml.safe_load(compose) or {}).get("services") or {}
        check_compose_matches_map(services, m)
        check_host_ports(m)
        check_database_list(m)
        check_cluster_matches_map(m)
        check_agents_table(agents, m)
        check_go_wiring(m)
        packages = root / m.path("web")
        for unit in m.units.values():
            check_documented_env(root / unit.path, unit.id, packages)
        check_one_proto_source(m)
        check_images_get_contract_files(m)
        check_calls(services, m)

    _report()
    return 1 if errors else 0


def _report() -> None:
    for w in warns:
        print(f"⚠️  {w}")
    for e in errors:
        print(f"❌ {e}")
    if not errors and not warns:
        print("✅ repo-doctor: no structural drift.")
    elif not errors:
        print(f"✅ repo-doctor: {len(warns)} warning(s), no runtime-breaking drift.")
    else:
        print(f"❌ repo-doctor: {len(errors)} error(s), {len(warns)} warning(s).")


if __name__ == "__main__":
    sys.exit(main())
