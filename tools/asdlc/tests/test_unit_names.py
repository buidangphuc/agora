"""A Go unit has one id, used for its service, address, database, image, principal and consumer groups (ADR-0023)."""
from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import units  # noqa: E402

REAL = units.load(ROOT)
GO = [u.id for u in REAL.of_kind("go")]
WITH_DB = [u.id for u in REAL.of_kind("go") if u.db]
CHART = [u.id for u in REAL.of_kind("go") if u.cluster == "chart"]
BESIDE = {"search": {"search-indexer"}, "analytics": {"ga4-relay"}}
OLD = {uid: {"listing": "domain"}.get(uid, uid) for uid in GO}
HISTORY = ("plans", "metrics", "openspec/changes/archive", "docs/adr", "packages/go/CHANGELOG.md",
           "docs/frontend/experiments", "docs/asdlc/baseline.md", "platform-e2e/env", ".gitleaksignore",
           "tools/asdlc/baseline.py", "tools/asdlc/tests/test_baseline.py")
FORMER_NAMES = ("e2e/scripts/spec_sync.py", "e2e/scripts/tests/test_spec_sync_ext.py")
PINNED = {"chat": ("contexts/messaging/chat/internal/inventory/inventory_test.go",)}
CALLERS = {"identity": {"eval", "notification", "ai"}, "eval": {"ai"}}


def documents(path: str) -> list[dict]:
    return [d for d in yaml.safe_load_all((ROOT / path).read_text(encoding="utf-8")) if d]


SERVICES = documents(units.COMPOSE)[0]["services"]
GITOPS = REAL.path("gitops")


def env(service: dict) -> dict[str, str]:
    values = service.get("environment") or {}
    return dict(v.split("=", 1) for v in values) if isinstance(values, list) else values


def service_list(path: str) -> list[str]:
    return next(d["data"]["SERVICES"] for d in documents(path) if "SERVICES" in (d.get("data") or {})).split()


def test_every_go_unit_has_its_final_place_and_name():
    assert len(GO) == 15
    assert [u.id for u in REAL.of_kind("go") if u.target_id or u.target_path] == []


@pytest.mark.parametrize("uid", GO)
def test_the_map_compose_and_the_cluster_use_the_id(uid):
    unit = REAL.unit(uid)
    assert (unit.name, unit.images, Path(unit.path).name) == (uid, [f"agora-{uid}"], uid)
    own = {name: s for name, s in SERVICES.items() if s.get("image") == f"agora-{uid}:local"}
    assert set(own) == {uid, *BESIDE.get(uid, ()), *([f"{uid}-migrate"] if unit.db else [])}
    assert [name for name, s in own.items() if "container_name" in s] == []


@pytest.mark.parametrize("uid", CHART)
def test_the_chart_the_image_list_and_the_secret_lists_use_the_id(uid):
    unit = REAL.unit(uid)
    chart = documents(f"{GITOPS}/services/{uid}.yaml")[0]
    assert (chart["name"], chart["env"]["GRPC_PORT"]) == (uid, str(unit.port))
    local = documents(f"{GITOPS}/envs/local.yaml")[0]
    assert f"agora-{uid}" in local["images"] and f"agora-{uid}" not in local["imageSources"]
    assert uid in service_list(f"{GITOPS}/platform/vault-config/vault-config.yaml")
    if unit.db:
        assert uid in service_list(f"{GITOPS}/platform/postgres/postgres.yaml")


@pytest.mark.parametrize("uid", WITH_DB)
def test_the_database_derives_from_the_id(uid):
    assert REAL.unit(uid).db == f"{uid}_db"
    assert f"/{uid}_db?" in env(SERVICES[uid])["DATABASE_URL"]


@pytest.mark.parametrize("uid", [uid for uid in GO if uid != "gateway"])
def test_every_address_derives_from_the_id(uid):
    key = f"UPSTREAM_{uid.upper()}_ADDR"
    values = {str(env(s)[key]) for s in SERVICES.values() if key in env(s)}
    assert values == {f"{uid}:{REAL.unit(uid).port}"}


@pytest.mark.parametrize("uid", GO)
def test_principals_consumer_groups_and_the_erasure_topic_derive_from_the_id(uid):
    folder = ROOT / REAL.path(uid)
    code = "\n".join(p.read_text(encoding="utf-8") for p in folder.rglob("*.go") if not p.name.endswith("_test.go"))
    assert f'= "{uid}"' in code
    assert set(re.findall(r'"service-([a-z-]+)"', code)) <= {uid, *CALLERS.get(uid, ())}
    groups = re.findall(r'GROUP" default:"([^"]+)"', code)
    assert [g for g in groups if not g.startswith(f"{uid}.")] == []
    dead_letters = set(re.findall(r'"(identity\.events\.[a-z.-]+\.dlq)"', code))
    assert dead_letters <= {f"identity.events.{uid}.dlq", *(["identity.events.analytics-relay.dlq"] if uid == "analytics" else [])}


@pytest.mark.parametrize("uid", GO)
def test_the_old_name_is_left_only_in_history(uid):
    old = OLD[uid]
    pathspec = ["--", ".", *(f":!{p}" for p in (*HISTORY, *FORMER_NAMES, *PINNED.get(uid, ())))]
    found = subprocess.run(["git", "grep", "-lIiE", f"team[-_]{old}([^a-z]|$)", *pathspec], cwd=ROOT, capture_output=True, text=True)
    assert found.stdout.splitlines() == []
    names = subprocess.run(["git", "ls-files", *pathspec], cwd=ROOT, capture_output=True, text=True).stdout.splitlines()
    assert [n for n in names if f"team-{old}" in n] == []
