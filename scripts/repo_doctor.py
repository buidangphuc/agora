#!/usr/bin/env python3
"""repo_doctor — static cross-repo drift checker for this polyrepo.

Catches the coherence gaps NO existing gate covers: a service that exists as a
directory but drifted out of docker-compose / the AGENTS.md §2 port table, port
collisions, and services missing the codegen/FEATURES wiring. Pure filesystem +
text, no Go/buf/docker needed, so it runs anywhere with PyYAML and in CI.

It also holds the workspace to platform-core/docs/contexts.yaml (ADR-0020): every
unit has a place in the map, and every synchronous call between units is declared. It
fails on a .proto outside platform-core/packages/proto and on codegen that reads
its input anywhere else (ADR-0021).

It is deliberately NARROW. Dynamic drift (spec↔e2e, contract breaking, build) is
owned by existing gates — the repo-doctor SKILL orchestrates those; this script
only does what a grep-and-cross-reference can do deterministically.

Usage:
  python scripts/repo_doctor.py            # check the workspace at CWD
  python scripts/repo_doctor.py --root .   # explicit root
Exit: 0 = no ERRORs (WARNs allowed), 1 = at least one ERROR (drift that breaks runtime).
"""

import argparse
import fnmatch
import json
import os
import re
import sys
from pathlib import Path
from typing import NamedTuple

try:
    import yaml
except ImportError:
    yaml = None

COMPOSE = "docker-compose.services.yaml"
AGENTS = "AGENTS.md"
CONTEXTS = "platform-core/docs/contexts.yaml"
PROTO_SOURCE = "platform-core/packages/proto"
UNIT_PREFIXES = ("team-", "platform-", "fe-")

errors: list[str] = []
warns: list[str] = []


def err(msg: str) -> None:
    errors.append(msg)


def warn(msg: str) -> None:
    warns.append(msg)


def load(root: Path, name: str) -> str:
    p = root / name
    return p.read_text(encoding="utf-8") if p.exists() else ""


def team_dirs(root: Path) -> list[str]:
    return sorted(
        p.name for p in root.iterdir() if p.is_dir() and p.name.startswith("team-")
    )


def compose_service_keys(text: str) -> set[str]:
    # keys at 2-space indent, e.g. "  team-order:" — good enough to test presence.
    return set(re.findall(r"(?m)^  ([a-z0-9-]+):\s*$", text))


def agents_table(text: str) -> dict[str, str | None]:
    """Map service name -> declared gRPC/HTTP port string (or None) from §2 rows."""
    rows: dict[str, str | None] = {}
    for m in re.finditer(r"\*\*(team-[a-z]+(?:-[a-z]+)*)\*\*", text):
        name = m.group(1)
        line = text[m.start() : text.find("\n", m.start())]
        # The port lives in the LAST column; earlier ':port' mentions in the
        # description (e.g. identity's JWKS :50063) must not win over :50053.
        ports = re.findall(r":(\d{2,5})", line)
        rows[name] = ports[-1] if ports else None
    return rows


ENV_ROW = re.compile(r"^\|\s*`([A-Z][A-Z0-9_]{2,})`\s*\|", re.M)
SRC_EXT = {".go", ".py", ".ts", ".tsx", ".js", ".mjs", ".sh", ".yaml", ".yml", ".mk"}
SKIP_DIRS = {"node_modules", ".git", ".next", ".venv", ".uv-cache", "generated", "vendor"}


def shared_packages(sd: Path) -> list[Path]:
    """The fe-platform packages a frontend app depends on: their code runs in the app."""
    manifest = sd / "package.json"
    if not manifest.exists():
        return []
    wanted = json.loads(manifest.read_text(encoding="utf-8")).get("dependencies") or {}
    return [
        p.parent
        for p in sorted((sd.parent / "fe-platform" / "packages").glob("*/package.json"))
        if json.loads(p.read_text(encoding="utf-8")).get("name") in wanted
    ]


def check_documented_env(sd: Path, name: str) -> None:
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
    for base, f in ((d, f) for d in [sd, *shared_packages(sd)] for f in d.rglob("*")):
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


class ContextMap(NamedTuple):
    units: set[str]
    calls: dict[tuple[str, str], list[str]]


CODE_EXT = {".go", ".py", ".ts", ".tsx", ".js", ".mjs"}
TEST_FILE = re.compile(r"(_test\.go|\.(test|spec)\.(ts|tsx|js|mjs))$|^test_.*\.py$")
ADDRESS_KEY = re.compile(r"_(ADDR|URL)$")
UPSTREAM_KEY = re.compile(r"^UPSTREAM_[A-Z0-9_]+_ADDR$")
CODE_ADDR = re.compile(r"\b[A-Z][A-Z0-9_]*_ADDR\b")
CODE_DEFAULT = re.compile(
    r"\b([A-Z][A-Z0-9_]*_(?:ADDR|URL))\b[\"']?\s*[:=,][^\"'\n]*\s*(?:default=)?[\"']([^\"'\n]*)[\"']"
)
BIND_ADDRESS = re.compile(r":\d+")
HOST = re.compile(r"(?<![A-Za-z0-9.-])([a-z0-9][a-z0-9-]*)(?=:\d)|//([a-z0-9][a-z0-9-]*)")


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


def unit_files(root: Path, pattern: str) -> list[Path]:
    found = []
    for unit in sorted(p for p in root.iterdir() if p.is_dir() and p.name.startswith(UNIT_PREFIXES)):
        for folder, subdirs, names in os.walk(unit):
            subdirs[:] = sorted(d for d in subdirs if d not in SKIP_DIRS)
            found += [Path(folder) / n for n in sorted(names) if fnmatch.fnmatch(n, pattern)]
    return found


def check_one_proto_source(root: Path) -> None:
    source = root / PROTO_SOURCE
    for f in unit_files(root, "*.proto"):
        if source not in f.parents:
            err(f"{f.relative_to(root)} is a second copy of the contract: {PROTO_SOURCE} is the only source (ADR-0021).")
    if yaml is None:
        return
    for f in unit_files(root, "buf.gen*.yaml"):
        if f.is_relative_to(root / "platform-core"):
            continue
        inputs = (yaml.safe_load(f.read_text(encoding="utf-8")) or {}).get("inputs") or []
        folders = [(f.parent / str(i.get("directory", ""))).resolve() for i in inputs]
        if not folders or any(folder != source for folder in folders):
            err(f"{f.relative_to(root)} must read its input from {PROTO_SOURCE} and nowhere else (ADR-0021).")


def load_context_map(root: Path) -> ContextMap | None:
    raw = load(root, CONTEXTS)
    if not raw:
        err(f"{CONTEXTS} not found: every unit needs a bounded context (ADR-0020).")
        return None
    try:
        data = yaml.safe_load(raw)
        listed = [u for c in data["contexts"].values() for u in c["units"]]
        listed += [u for group in data["outside"].values() for u in group]
        calls = {
            (caller, callee): list(envs)
            for caller, callees in data["calls"].items()
            for callee, envs in callees.items()
        }
        specs = dict(data["specs"])
    except (yaml.YAMLError, KeyError, TypeError, AttributeError) as e:
        err(f"{CONTEXTS} is malformed: {type(e).__name__}: {e}")
        return None

    units = set(listed)
    for unit in sorted(u for u in units if listed.count(u) > 1):
        err(f"{CONTEXTS} lists {unit} twice; a unit has exactly one place in the map.")
    for unit in sorted({u for pair in calls for u in pair} - units):
        err(f"{CONTEXTS} declares a call with {unit}, which is not a unit of the map.")
    for spec, unit in sorted(specs.items()):
        if unit not in units:
            err(f"{CONTEXTS} maps spec {spec} to {unit}, which is not a unit of the map.")
        if (root / "openspec/specs").is_dir() and not (root / "openspec/specs" / spec).is_dir():
            err(f"{CONTEXTS} maps spec {spec}, but openspec/specs/{spec}/ does not exist.")
    return ContextMap(units, calls)


def check_units_have_contexts(root: Path, units: set[str]) -> None:
    present = {p.name for p in root.iterdir() if p.is_dir() and p.name.startswith(UNIT_PREFIXES)}
    for unit in sorted(present - units):
        err(f"{unit}/ has no bounded context in {CONTEXTS} (ADR-0020).")
    for unit in sorted(units - present):
        warn(f"{CONTEXTS} lists {unit} but there is no {unit}/ directory.")


def compose_unit(key: str, service: dict, units: set[str]) -> str | None:
    build = service.get("build") or ""
    context = build.get("context", "") if isinstance(build, dict) else build
    image = str(service.get("image") or "").split(":")[0]
    for name in (str(context).removeprefix("./").rstrip("/"), image, key):
        if name in units:
            return name
    return None


def compose_env(service: dict) -> dict[str, str]:
    env = service.get("environment") or {}
    if isinstance(env, list):
        env = dict(entry.partition("=")[::2] for entry in env)
    return {k: "" if v is None else str(v) for k, v in env.items()}


def named_units(value: str, hosts: dict[str, str]) -> set[str]:
    return {hosts[h] for h in map("".join, HOST.findall(value)) if h in hosts}


def check_team_ai_code(text: str, cmap: ContextMap, hosts: dict[str, str]) -> None:
    declared = {env for (caller, _), envs in cmap.calls.items() if caller == "team-ai" for env in envs}
    defaults: dict[str, set[str]] = {}
    for name, value in CODE_DEFAULT.findall(text):
        defaults.setdefault(name, set()).add(value)

    reported = set()
    for name, values in sorted(defaults.items()):
        callees = set().union(*(named_units(value, hosts) for value in values)) - {"team-ai"}
        for callee in sorted(callees):
            if ("team-ai", callee) not in cmap.calls:
                reported.add(name)
                err(f"team-ai code calls {callee} (default of {name}) but {CONTEXTS} does not declare it (ADR-0020).")

    for name in sorted(set(CODE_ADDR.findall(text)) - declared - reported):
        values = defaults.get(name)
        if values and all(BIND_ADDRESS.fullmatch(value) for value in values):
            continue
        err(f"team-ai code reads {name}, which no team-ai call in {CONTEXTS} declares (ADR-0020).")


def check_calls(root: Path, compose: str, cmap: ContextMap) -> None:
    services = (yaml.safe_load(compose) or {}).get("services") or {}
    owners = {key: compose_unit(key, svc, cmap.units) for key, svc in services.items()}
    hosts = {unit: unit for unit in cmap.units}
    for key, svc in services.items():
        if owners[key]:
            hosts[key] = owners[key]
            hosts[svc.get("container_name") or key] = owners[key]

    used: set[tuple[str, str]] = set()
    for key, svc in services.items():
        caller = owners[key]
        if not caller:
            continue
        for name, value in compose_env(svc).items():
            if not ADDRESS_KEY.search(name):
                continue
            callees = named_units(value, hosts) - {caller}
            if UPSTREAM_KEY.match(name) and value.strip() and not callees:
                err(f"{key} in {COMPOSE} sets {name}={value}, which names no other unit of {CONTEXTS}.")
            for callee in sorted(callees):
                used.add((caller, callee))
                if (caller, callee) not in cmap.calls:
                    err(
                        f"{caller} calls {callee} ({name} on {key} in {COMPOSE}) but {CONTEXTS} "
                        "does not declare it: declare the call or remove it (ADR-0020)."
                    )

    ai_dir = root / "team-ai"
    if ai_dir.is_dir():
        check_team_ai_code(code_text(ai_dir), cmap, hosts)

    code: dict[str, str] = {}
    for (caller, callee), envs in cmap.calls.items():
        if (caller, callee) in used or not (root / caller).is_dir():
            continue
        if caller not in code:
            code[caller] = code_text(root / caller)
        if not any(re.search(rf"\b{re.escape(env)}\b", code[caller]) for env in envs):
            warn(
                f"{CONTEXTS} declares {caller} -> {callee} ({', '.join(envs)}) but neither {COMPOSE} "
                f"nor {caller}/ code uses it."
            )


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
    if errors:
        _report()
        return 1

    dirs = team_dirs(root)
    ckeys = compose_service_keys(compose)
    table = agents_table(agents)

    # A. Every service directory must be registered to run and documented.
    for d in dirs:
        if d not in ckeys:
            err(
                f"{d}/ exists but has no service in {COMPOSE} — it won't run in the stack."
            )
        if d not in table:
            warn(
                f"{d}/ exists but is missing from the AGENTS.md §2 port table (doc drift)."
            )

    # A2. Reverse: a documented/compose service with no directory.
    for name in table:
        if name not in dirs:
            warn(f"AGENTS.md documents {name} but there is no {name}/ directory.")

    # B. Port collisions in the documented port table.
    seen: dict[str, str] = {}
    for name, port in table.items():
        if not port:
            continue
        if port in seen:
            err(f"Port :{port} is claimed by BOTH {seen[port]} and {name} (collision).")
        else:
            seen[port] = name

    # C. Per-service wiring hygiene (Go services).
    # The gateway is the edge (no business capabilities); a worker (cmd/consumer,
    # no request-serving RPC) owns no user-facing capabilities either — neither is
    # tracked by the spec↔e2e gate, so FEATURES.yaml is not expected of them.
    EDGE = {"team-gateway"}
    for d in dirs:
        sd = root / d
        is_go = (sd / "go.mod").exists()
        if not is_go:
            continue
        is_worker = (sd / "cmd" / "consumer").exists()
        serves_capabilities = d not in EDGE and not is_worker
        if serves_capabilities and not (sd / "FEATURES.yaml").exists():
            warn(
                f"{d}/ has no FEATURES.yaml — spec↔e2e gate can't track its capabilities."
            )
        has_bufgen = (sd / "buf.gen.yaml").exists()
        has_out = (sd / "generated").exists()
        if has_bufgen and not has_out:
            warn(
                f"{d}/ has buf.gen.yaml but no generated/ — codegen not run (contract drift)."
            )

    # D. Documented env vars must be used by the code.
    for p in sorted(root.iterdir()):
        if p.is_dir() and p.name.startswith(("team-", "platform-")):
            check_documented_env(p, p.name)

    # E. The contract has one source, and codegen reads it there.
    check_one_proto_source(root)

    if yaml is None:
        err(f"PyYAML is not installed, so {CONTEXTS} was not checked: use platform-e2e/.venv/bin/python.")
    elif cmap := load_context_map(root):
        check_units_have_contexts(root, cmap.units)
        check_calls(root, compose, cmap)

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
