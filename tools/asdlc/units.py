#!/usr/bin/env python3
"""The one reader of units.yaml: every unit's path, runtime name, port, database, cluster kind and risk.

Tools ask for a unit by its map key or by its final id (`target_id` until the unit moves, the key after),
so moving or renaming a unit changes units.yaml and no tool.

Usage:
  python tools/asdlc/units.py --check [--base R] # map against the tree, counts against those of commit R; exit 1 on errors
  python tools/asdlc/units.py --counts           # print the counts as YAML
  python tools/asdlc/units.py --path ID          # directory of a unit or a shared path
  python tools/asdlc/units.py --list [--kind K]  # `<final id> <path>` per line
  python tools/asdlc/units.py --affected [--kind K] < changed-files
"""
from __future__ import annotations

import argparse
import fnmatch
import os
import re
import subprocess
import sys
import tempfile
from collections import Counter
from dataclasses import dataclass, field
from pathlib import Path

import yaml

MAP = "units.yaml"
FALL = "Counts-Fall"
ROUTED = "routed_files"
COMPOSE = "infra/compose/services.yaml"
KINDS = ("go", "python", "web", "web-packages", "contract", "gitops", "e2e")
SERVICE_KINDS = ("go", "python", "web")
CLUSTERS = ("chart", "manifest", "none")
RISK_TAGS = ("auth", "payment", "pii", "proto", "release")
SUBDOMAINS = ("core", "supporting", "generic")
SKIP_DIRS = {"node_modules", ".git", ".next", ".venv", ".uv-cache", "generated", "vendor", "__pycache__"}
TEMPLATES = "templates"
FAST_LOADER = getattr(yaml, "CSafeLoader", yaml.SafeLoader)
PLACEHOLDER = re.compile(r"\{([a-z0-9-]+)\}")
FORMER_NAMES = {
    "team-frontend": "buyer", "team-frontend-seller": "seller", "team-frontend-admin": "admin", "fe-platform": "web",
    "team-identity": "identity", "team-verification": "verification", "team-domain": "listing", "team-search": "search",
    "team-order": "order", "team-payment": "payment", "team-promotion": "promotion", "team-referral": "referral",
    "team-sharing": "referral", "team-engagement": "engagement", "team-chat": "chat", "team-notification": "notification",
    "team-audit": "audit", "team-ai": "ai", "team-eval": "eval", "team-analytics": "analytics", "team-gateway": "gateway",
    "platform-recsys": "recsys", "platform-modelserve": "modelserve", "platform-featurestore": "featurestore",
    "platform-finetune": "finetune", "platform-langfuse": "langfuse-setup", "platform-forecast": "forecast",
    "platform-core": "contracts", "platform-gitops": "gitops", "platform-e2e": "e2e", "deploy": "cluster",
}


class UnitMapError(ValueError):
    pass


class _Loader(yaml.SafeLoader):
    pass


def _mapping(loader: _Loader, node: yaml.MappingNode) -> dict:
    seen = set()
    for key, _ in node.value:
        name = loader.construct_object(key, deep=True)
        if name in seen:
            raise UnitMapError(f"{MAP} lists {name} twice (line {key.start_mark.line + 1}).")
        seen.add(name)
    return loader.construct_mapping(node, deep=True)


_Loader.add_constructor(yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG, _mapping)


@dataclass(frozen=True)
class Unit:
    id: str
    path: str
    kind: str
    cluster: str
    name: str | None = None
    subdomain: str | None = None
    port: int | None = None
    db: str | None = None
    images: list[str] = field(default_factory=list)
    risk: list[str] = field(default_factory=list)
    calls: dict[str, list[str]] = field(default_factory=dict)
    specs: list[str] = field(default_factory=list)
    target_path: str | None = None
    target_id: str | None = None
    merge: bool = False

    @property
    def final_id(self) -> str:
        return self.target_id or self.id

    @property
    def place(self) -> str:
        return self.target_path or self.path

    @property
    def migrations(self) -> str | None:
        folder, _, name = self.path.rpartition("/")
        return f"{folder}/migrations/{name}" if self.db else None


@dataclass(frozen=True)
class Shared:
    id: str
    path: str
    kind: str | None = None
    risk: list[str] = field(default_factory=list)
    target_path: str | None = None


def _under(path: str, folder: str) -> bool:
    return path == folder or path.startswith(folder + "/")


class UnitMap:
    def __init__(self, data: dict, root: Path):
        self.root = Path(root)
        self.contexts: dict[str, str] = dict(data["contexts"])
        self.outside: list[str] = list(data["outside"])
        self.inputs: dict[str, list[str]] = dict(data["inputs"])
        self.other: list[str] = list(data["other"])
        self.units = {k: self._unit(k, v) for k, v in data["units"].items()}
        self.shared = {k: Shared(id=k, **v) for k, v in data["shared"].items()}

    @staticmethod
    def _unit(key: str, raw: dict) -> Unit:
        unit = Unit(id=key, **raw)
        images = unit.images
        if not images and unit.kind in SERVICE_KINDS:
            images = [unit.name or key] if unit.target_id else [f"agora-{key}"]
        name = unit.name or (key if unit.kind in SERVICE_KINDS else None)
        return Unit(**{**unit.__dict__, "images": images, "name": name})

    def find(self, uid: str) -> Unit | None:
        if uid in self.units:
            return self.units[uid]
        return next((u for u in self.units.values() if u.target_id == uid and not u.merge), None)

    def unit(self, uid: str) -> Unit:
        found = self.find(uid)
        if found is None:
            raise UnitMapError(f"{MAP} has no unit {uid}.")
        return found

    def path(self, uid: str) -> str:
        return self.shared[uid].path if uid in self.shared else self.unit(uid).path

    def expand(self, text: str) -> str:
        return PLACEHOLDER.sub(lambda m: self.path(m.group(1)), text)

    def by_path(self, path: str | None) -> Unit | None:
        return next((u for u in self.units.values() if u.path == path), None)

    def by_name(self, name: str) -> Unit | None:
        return next((u for u in self.units.values() if u.name == name), None)

    def by_image(self, image: str) -> Unit | None:
        return next((u for u in self.units.values() if image in u.images), None)

    def of_kind(self, *kinds: str) -> list[Unit]:
        return [u for u in self.units.values() if u.kind in kinds]

    def context(self, unit: Unit) -> str | None:
        parts = unit.place.split("/")
        return parts[1] if parts[0] == "contexts" and len(parts) == 3 else None

    def risk_paths(self) -> dict[str, list[str]]:
        out: dict[str, list[str]] = {tag: [] for tag in RISK_TAGS}
        for entry in (*self.units.values(), *self.shared.values()):
            for tag in entry.risk:
                out[tag].append(entry.path)
        for unit in self.units.values():
            if unit.migrations and (self.root / unit.migrations).is_dir():
                for tag in unit.risk:
                    out[tag].append(unit.migrations)
        return out

    def _inputs(self, unit: Unit) -> list[str]:
        raw = [*self.inputs.get(unit.kind, []), *self.inputs.get(unit.final_id, [])]
        return [self.expand(p.removeprefix("?")) for p in raw] + ([f"{unit.migrations}/"] if unit.migrations else [])

    def affected(self, files: list[str], *kinds: str) -> list[Unit]:
        def hit(unit: Unit) -> bool:
            inputs = self._inputs(unit)
            return any(
                _under(f, unit.path) or any(f == p or (p.endswith(("/", "-")) and f.startswith(p)) for p in inputs)
                for f in files
            )

        return [u for u in self.units.values() if (not kinds or u.kind in kinds) and hit(u)]

    def structure_errors(self) -> list[str]:
        errs = []
        for u in self.units.values():
            where = f"{MAP}: {u.id}"
            for value, allowed, what in (
                (u.kind, KINDS, "kind"),
                (u.cluster, CLUSTERS, "cluster"),
                (u.subdomain or "core", SUBDOMAINS, "subdomain"),
            ):
                if value not in allowed:
                    errs.append(f"{where} has {what} {value!r}; use one of {', '.join(allowed)}.")
            if u.place.startswith("contexts/"):
                if self.context(u) not in self.contexts:
                    errs.append(f"{where} is at {u.place}, which names no context of the map (ADR-0020).")
                elif not u.subdomain:
                    errs.append(f"{where} is in a context, so it needs a subdomain.")
            elif u.place.split("/")[0] not in self.outside:
                errs.append(f"{where} at {u.place} has no bounded context and no place outside them (ADR-0020).")
            for callee in u.calls:
                if callee not in self.units:
                    errs.append(f"{MAP} declares a call from {u.id} to {callee}, which is not a unit of the map.")
        for entry in (*self.units.values(), *self.shared.values()):
            for tag in sorted(set(entry.risk) - set(RISK_TAGS)):
                errs.append(f"{MAP}: {entry.id} has unknown risk tag {tag}.")
        for what, values in (
            ("id", [u.final_id for u in self.units.values() if not u.merge] + list(self.shared)),
            ("path", [u.path for u in self.units.values()]),
            ("name", [u.name for u in self.units.values() if u.name]),
            ("port", [u.port for u in self.units.values() if u.port]),
            ("database", [u.db for u in self.units.values() if u.db]),
            ("spec", [s for u in self.units.values() for s in u.specs]),
        ):
            errs += [f"{MAP} lists {what} {v} twice." for v, n in Counter(values).items() if n > 1]
        ids = {u.final_id for u in self.units.values()}
        for key, patterns in self.inputs.items():
            if key not in KINDS and key not in ids:
                errs.append(f"{MAP}: inputs names {key}, which is neither a kind nor a unit.")
            for name in PLACEHOLDER.findall(" ".join(patterns)):
                if name not in self.shared and self.find(name) is None:
                    errs.append(f"{MAP}: inputs of {key} name {{{name}}}, which is not in the map.")
        return errs

    def path_errors(self) -> list[str]:
        errs = [
            f"{MAP} lists {e.id} but there is no {e.path}/ directory."
            for e in (*self.units.values(), *self.shared.values())
            if not (self.root / e.path).is_dir()
        ]
        known = {u.path for u in self.units.values()}
        for manifest in self._walk_manifests():
            folder = manifest.parent.relative_to(self.root).as_posix()
            if folder not in known:
                errs.append(f"{folder}/ has a FEATURES.yaml but is not a unit of {MAP}.")
        return errs

    def stray_dirs(self) -> list[str]:
        mapped = [e.path for e in (*self.units.values(), *self.shared.values())]
        mapped += [u.migrations for u in self.units.values() if u.migrations]
        strays = []

        def visit(folder: Path) -> None:
            for d in sorted(p for p in folder.iterdir() if p.is_dir()):
                rel = d.relative_to(self.root).as_posix()
                if d.name.startswith(".") or d.name in SKIP_DIRS or rel in self.other or rel in mapped:
                    continue
                if any(p.startswith(rel + "/") for p in mapped):
                    visit(d)
                else:
                    strays.append(rel)

        visit(self.root)
        return strays

    def input_errors(self) -> list[str]:
        errs = []
        for key, patterns in self.inputs.items():
            for raw in patterns:
                if raw.startswith("?"):
                    continue
                path = self.expand(raw)
                found = any((self.root / path).parent.glob(f"{Path(path).name}*")) if path.endswith("-") else (self.root / path).exists()
                if not found:
                    errs.append(f"{MAP}: input {raw} of {key} matches nothing in the tree.")
        return errs

    def _walk(self, start: Path, pattern: str) -> list[Path]:
        found = []
        for folder, subdirs, names in os.walk(start):
            rel = Path(folder).relative_to(self.root).as_posix()
            subdirs[:] = sorted(
                d for d in subdirs
                if not d.startswith(".") and d not in SKIP_DIRS and (d if rel == "." else f"{rel}/{d}") not in self.other
            )
            found += [Path(folder) / n for n in sorted(names) if fnmatch.fnmatch(n, pattern)]
        return found

    def _walk_manifests(self) -> list[Path]:
        return self._walk(self.root, "FEATURES.yaml")

    def files(self, pattern: str) -> list[Path]:
        folders = {e.path for e in (*self.units.values(), *self.shared.values())}
        outer = sorted(p for p in folders if not any(_under(p, q) for q in folders if q != p))
        return [f for p in outer for f in self._walk(self.root / p, pattern)]

    def manifests(self) -> list[tuple[Unit, Path]]:
        errs = self.path_errors()
        if errs:
            raise UnitMapError("\n".join(errs))
        paths = ((u, self.root / u.path / "FEATURES.yaml") for u in self.units.values())
        return sorted(((u, p) for u, p in paths if p.is_file()), key=lambda pair: pair[1])

    def codegen_files(self) -> list[Path]:
        return [f for f in self.files("buf.gen*.yaml") if TEMPLATES not in f.relative_to(self.root).parts]

    def counts(self) -> dict:
        features: Counter = Counter()
        manifests = self.manifests()
        for _, path in manifests:
            for feature in (yaml.load(path.read_text(encoding="utf-8"), FAST_LOADER) or {}).get("features") or []:
                features[feature.get("status")] += 1
        compose = self.root / COMPOSE
        services = (yaml.safe_load(compose.read_text(encoding="utf-8")) or {}).get("services") if compose.exists() else {}
        return {
            "units": len(self.units),
            "manifests": len(manifests),
            "features": {
                "automated": features["automated"],
                "automated_or_planned": features["automated"] + features["planned"],
                "manual": features["manual"],
                "not-testable": features["not-testable"],
            },
            "compose_services": len(services or {}),
            "codegen_files": len(self.codegen_files()),
        }


def load(root: Path | str) -> UnitMap:
    path = Path(root) / MAP
    if not path.is_file():
        raise UnitMapError(f"{MAP} not found in {root}: every unit needs a place in the map (ADR-0020).")
    try:
        return UnitMap(yaml.load(path.read_text(encoding="utf-8"), _Loader), Path(root))
    except (yaml.YAMLError, KeyError, TypeError, AttributeError) as e:
        raise UnitMapError(f"{MAP} is malformed: {type(e).__name__}: {e}") from e


def git(root: Path, *args: str) -> str:
    return subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True, check=True).stdout


def all_counts(root: Path, files: list[str] | None = None) -> dict:
    import asdlc_config

    routed = asdlc_config.routed_files(root, files=files)
    return {**load(root).counts(), ROUTED: {tag: len(found) for tag, found in routed.items()}}


def counts_at(root: Path, commit: str) -> dict:
    with tempfile.TemporaryDirectory() as folder:
        archive = Path(folder) / "tree.tar"
        git(root, "archive", "-o", str(archive), commit)
        tree = Path(folder) / "tree"
        tree.mkdir()
        subprocess.run(["tar", "-xf", str(archive), "-C", str(tree)], check=True)
        return all_counts(tree, git(root, "ls-tree", "-r", "-z", "--name-only", commit).split("\0")[:-1])


def fallen(counts: dict, before: dict, prefix: str = "") -> list[str]:
    errs = []
    for key, had in before.items():
        have = counts.get(key)
        if isinstance(had, dict):
            errs += fallen(have or {}, had, f"{prefix}{key}.")
        elif (have or 0) < had:
            errs.append(f"{prefix}{key}: {have or 0}, the base has {had}; right only with a commit trailer `{FALL}: <reason>`.")
    return errs


def count_errors(root: Path, base: str) -> list[str]:
    if git(root, "log", f"--format=%(trailers:key={FALL},valueonly)", f"{base}..HEAD").strip():
        return []
    return fallen(all_counts(root), counts_at(root, git(root, "merge-base", base, "HEAD").strip()))


def check(root: Path, base: str | None = None) -> list[str]:
    m = load(root)
    errs = m.structure_errors() + m.path_errors()
    errs += [f"{d}/ is not in {MAP} (ADR-0020)." for d in m.stray_dirs()]
    return errs or m.input_errors() + (count_errors(root, base) if base else [])


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[2])
    mode = ap.add_mutually_exclusive_group(required=True)
    mode.add_argument("--check", action="store_true")
    mode.add_argument("--counts", action="store_true")
    mode.add_argument("--path", metavar="ID")
    mode.add_argument("--list", action="store_true")
    mode.add_argument("--affected", action="store_true")
    ap.add_argument("--base", metavar="REF")
    ap.add_argument("--kind", action="append", default=[], choices=KINDS)
    a = ap.parse_args()
    root = a.root.resolve()
    try:
        if a.check:
            errs = check(root, a.base)
            for e in errs:
                print(f"ERROR: {e}", file=sys.stderr)
            if not errs:
                print(f"{MAP}: OK, {len(load(root).units)} units")
            return 1 if errs else 0
        m = load(root)
        if a.path:
            print(m.path(a.path))
        elif a.counts:
            print(yaml.safe_dump(m.counts(), sort_keys=False), end="")
        else:
            found = m.affected(sys.stdin.read().splitlines(), *a.kind) if a.affected else m.units.values()
            for u in found:
                if not a.kind or u.kind in a.kind:
                    print(u.final_id, u.path)
    except UnitMapError as e:
        print(f"ERROR: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
