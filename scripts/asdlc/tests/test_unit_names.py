"""A moved unit has one id, used for its service, address, database, image, principal and consumer groups (ADR-0023)."""
from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "scripts"))
import units  # noqa: E402

REAL = units.load(ROOT)
MOVED = [u.id for u in REAL.of_kind("go") if not u.target_id]
HISTORY = ("plans", "metrics", "openspec/changes/archive", "platform-core/docs/ADR", "packages/go/CHANGELOG.md",
           "fe-platform/docs/experiments", ".gitleaksignore")


def documents(path: str) -> list[dict]:
    return [d for d in yaml.safe_load_all((ROOT / path).read_text(encoding="utf-8")) if d]


SERVICES = documents(units.COMPOSE)[0]["services"]
GITOPS = REAL.path("gitops")


def env(service: dict) -> dict[str, str]:
    values = service.get("environment") or {}
    return dict(v.split("=", 1) for v in values) if isinstance(values, list) else values


def service_list(path: str) -> list[str]:
    return next(d["data"]["SERVICES"] for d in documents(path) if "SERVICES" in (d.get("data") or {})).split()


def test_the_pilot_units_are_moved():
    assert {"audit", "order"} <= set(MOVED)


@pytest.mark.parametrize("uid", MOVED)
def test_the_map_compose_and_the_cluster_use_the_id(uid):
    unit = REAL.unit(uid)
    assert (unit.name, unit.images, Path(unit.path).name) == (uid, [f"agora-{uid}"], uid)
    own = {name: s for name, s in SERVICES.items() if s.get("image") == f"agora-{uid}:local"}
    assert {uid, f"{uid}-migrate"} == set(own)
    assert [name for name, s in own.items() if "container_name" in s] == []
    chart = documents(f"{GITOPS}/services/{uid}.yaml")[0]
    assert (chart["name"], chart["env"]["GRPC_PORT"]) == (uid, str(unit.port))
    assert uid in documents(f"{GITOPS}/envs/local.yaml")[0]["images"]
    assert documents(f"{GITOPS}/envs/local.yaml")[0]["imageSources"][uid] == f"agora-{uid}:local"
    for path in (f"{GITOPS}/platform/postgres/postgres.yaml", f"{GITOPS}/platform/vault-config/vault-config.yaml"):
        assert uid in service_list(path), path


@pytest.mark.parametrize("uid", MOVED)
def test_the_database_and_the_addresses_derive_from_the_id(uid):
    unit = REAL.unit(uid)
    assert unit.db == f"{uid}_db"
    assert f"/{uid}_db?" in env(SERVICES[uid])["DATABASE_URL"]
    key = f"UPSTREAM_{uid.upper()}_ADDR"
    values = {str(env(s)[key]) for s in SERVICES.values() if key in env(s)}
    assert values == {f"{uid}:{unit.port}"}


@pytest.mark.parametrize("uid", MOVED)
def test_principals_consumer_groups_and_the_erasure_topic_derive_from_the_id(uid):
    folder = ROOT / REAL.path(uid)
    code = "\n".join(p.read_text(encoding="utf-8") for p in folder.rglob("*.go") if not p.name.endswith("_test.go"))
    assert f'= "{uid}"' in code
    assert set(re.findall(r'"service-([a-z-]+)"', code)) <= {uid}
    groups = re.findall(r'CONSUMER_GROUP" default:"([^"]+)"', code)
    assert [g for g in groups if not g.startswith(f"{uid}.")] == []
    dead_letters = set(re.findall(r'"(identity\.events\.[a-z.-]+\.dlq)"', code))
    assert dead_letters <= {f"identity.events.{uid}.dlq"}


@pytest.mark.parametrize("uid", MOVED)
def test_the_old_name_is_left_only_in_history(uid):
    pathspec = ["--", ".", *(f":!{p}" for p in HISTORY)]
    found = subprocess.run(["git", "grep", "-lIiE", f"team[-_]{uid}([^a-z]|$)", *pathspec], cwd=ROOT, capture_output=True, text=True)
    assert found.stdout.splitlines() == []
    names = subprocess.run(["git", "ls-files", *pathspec], cwd=ROOT, capture_output=True, text=True).stdout.splitlines()
    assert [n for n in names if f"team-{uid}" in n] == []
