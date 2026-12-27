"""What units.yaml says the local compose stack must hold."""
from __future__ import annotations

import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import units  # noqa: E402

BESIDE = {"search": {"search-indexer"}, "analytics": {"ga4-relay"}}
HELD_BY = {("search", "UPSTREAM_AI_ADDR"): "search-indexer"}


def go_services(m: units.UnitMap) -> list[str]:
    return sorted(n for u in m.of_kind("go") for n in (u.name, *BESIDE.get(u.id, ())))


def db_services(m: units.UnitMap) -> list[str]:
    return sorted(u.name for u in m.of_kind("go") if u.db)


def required_settings(m: units.UnitMap) -> dict[str, list[str]]:
    required: dict[str, list[str]] = {}
    for u in m.of_kind("go"):
        for keys in u.calls.values():
            for key in keys:
                required.setdefault(HELD_BY.get((u.id, key), u.name), []).append(key)
    return required


def go_run(m: units.UnitMap, services: dict) -> list[str]:
    paths = {u.path for u in m.of_kind("go")}

    def built_as_go(build: dict) -> bool:
        dockerfile = str(build.get("dockerfile", ""))
        return dockerfile.endswith("/go.Dockerfile") or dockerfile.rpartition("/")[0] in paths

    images = {s["image"] for s in services.values() if built_as_go(s.get("build") or {})}
    return sorted(n for n, s in services.items() if s.get("image") in images)


def absent(expected: list[str], services: dict) -> list[str]:
    return [n for n in expected if n not in services]


def unset(required: dict[str, list[str]], services: dict) -> list[tuple[str, str]]:
    out = []
    for name, keys in required.items():
        env = (services.get(name) or {}).get("environment") or {}
        if not isinstance(env, dict):
            env = dict(item.partition("=")[::2] for item in env)
        out += [(name, key) for key in keys if not env.get(key)]
    return out
