"""Compose environment of the Go services.

referral serves SharingService too (ADR-0022): one compose service, one database, one erasure dead-letter topic.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
sys.path.insert(0, str(Path(__file__).resolve().parent))
import compose_units  # noqa: E402
import units  # noqa: E402

MAP = units.load(ROOT)
WITH_DB = [u for u in MAP.units.values() if u.db]
LOGIN = re.compile(r"postgres://(\w+):(\w+)@postgres:5432/(\w+)\?sslmode=disable")
COMPOSE = ROOT / "infra/compose/services.yaml"
TOPICS = ROOT / "infra/compose/topics.txt"


def _referral_env() -> dict:
    svc = yaml.safe_load(COMPOSE.read_text())["services"]["referral"]
    env = svc["environment"]
    if isinstance(env, dict):
        return {k: str(v) for k, v in env.items()}
    return dict(item.split("=", 1) for item in env)


def test_removed_enable_flag_is_ignored_referral_does_not_set_database_enabled():
    assert "DATABASE_ENABLED" not in _referral_env()


def test_removed_enable_flag_is_ignored_referral_keeps_other_environment():
    env = _referral_env()
    assert env["DATABASE_URL"].startswith("postgres://referral_app:")
    assert env["GRPC_PORT"] == "50062"
    assert env["ENV"] == "local"


def test_sharing_runs_inside_referral():
    topics = TOPICS.read_text().split()
    services = yaml.safe_load(COMPOSE.read_text())["services"]
    assert not [name for name in services if "sharing" in name]
    assert "UPSTREAM_SHARING_ADDR" not in _env_of(services["gateway"])
    assert "identity.events.sharing.dlq" not in topics
    assert "identity.events.referral.dlq" in topics


REQUIRED_UPSTREAMS = compose_units.required_settings(MAP)
GO_SERVICES = compose_units.go_services(MAP)


def _all() -> dict:
    return yaml.safe_load(COMPOSE.read_text())["services"]


def _env_of(svc: dict) -> dict:
    env = svc.get("environment") or {}
    if isinstance(env, dict):
        return {k: str(v) for k, v in env.items()}
    return dict(item.partition("=")[::2] for item in env)


def test_a_go_service_waits_for_its_migration_and_no_removed_key_remains_required_upstreams_set():
    assert compose_units.unset(REQUIRED_UPSTREAMS, _all()) == []


def test_a_go_service_waits_for_its_migration_and_no_removed_key_remains_every_go_service_has_env():
    services = _all()
    assert compose_units.absent(GO_SERVICES, services) == []
    assert compose_units.go_run(MAP, services) == GO_SERVICES
    for name in GO_SERVICES:
        assert _env_of(services[name]).get("ENV") == "local", name


def test_a_unit_that_compose_does_not_have_is_named(tmp_path):
    data = yaml.safe_load((ROOT / units.MAP).read_text(encoding="utf-8"))
    data["units"]["made-up"] = {
        "path": "contexts/audit/made-up", "name": "made-up", "kind": "go", "subdomain": "generic", "db": "made_up_db",
        "cluster": "chart", "calls": {"audit": ["UPSTREAM_AUDIT_ADDR"]},
    }
    data["units"]["gateway"]["calls"]["made-up"] = ["UPSTREAM_MADE_UP_ADDR"]
    (tmp_path / units.MAP).write_text(yaml.safe_dump(data), encoding="utf-8")
    grown, services = units.load(tmp_path), _all()
    assert compose_units.absent(compose_units.go_services(grown), services) == ["made-up"]
    assert compose_units.absent(compose_units.db_services(grown), services) == ["made-up"]
    assert sorted(compose_units.unset(compose_units.required_settings(grown), services)) == [
        ("gateway", "UPSTREAM_MADE_UP_ADDR"), ("made-up", "UPSTREAM_AUDIT_ADDR")]


def test_a_go_service_waits_for_its_migration_and_no_removed_key_remains_enable_flags_absent_everywhere():
    removed = {
        "KAFKA_ENABLED",
        "OUTBOX_ENABLED",
        "DATABASE_ENABLED",
        "FEATURE_FLAGS_ENABLED",
        "GA4_RELAY_PROBE_PORT",
        "GA4_EXPORT_SOURCE",
    }
    for name, svc in _all().items():
        if name in ("ai", "buyer"):
            continue
        assert not removed & set(_env_of(svc)), name


def test_a_migrate_service_runs_the_migration_image_of_its_context():
    services = _all()
    assert {name for name in services if name.endswith("-migrate")} == {f"{u.name}-migrate" for u in WITH_DB}
    for unit in WITH_DB:
        job, context = services[f"{unit.name}-migrate"], MAP.context(unit)
        assert job["image"] == f"agora-{context}-migrations:local", unit.name
        assert job["build"] == {
            "context": ".",
            "dockerfile": "infra/docker/migrations.Dockerfile",
            "args": {"UNIT": f"contexts/{context}/migrations"},
        }, unit.name
        assert job["command"] == [unit.name]
        assert set(_env_of(job)) == {"DATABASE_URL"}, unit.name
        assert "volumes" not in job, unit.name
        assert job["restart"] == "no", unit.name
        assert job["depends_on"] == {"postgres": {"condition": "service_healthy"}}, unit.name


def test_a_service_and_its_migrate_job_use_different_logins():
    services = _all()
    for unit in WITH_DB:
        migrator = LOGIN.fullmatch(_env_of(services[f"{unit.name}-migrate"])["DATABASE_URL"])
        assert migrator.groups() == (f"{unit.name}_migrator", f"{unit.name}_migrator_pass", unit.db)
    checked = set()
    for name, service in services.items():
        url = _env_of(service).get("DATABASE_URL")
        if url is None or name.endswith("-migrate"):
            continue
        login, password, database = LOGIN.fullmatch(url).groups()
        assert (login, password) == (database.removesuffix("_db") + "_app", f"{login}_pass"), name
        checked.add(database)
    assert checked == {u.db for u in WITH_DB}


def test_only_postgres_knows_the_password_of_the_read_only_role():
    files = [*COMPOSE.parent.glob("*.yaml"), *(ROOT / "e2e/compose").glob("*.yaml")]
    holders = {name for f in files for name, service in (yaml.safe_load(f.read_text().replace("!override", "").replace("!reset", ""))["services"]).items()
               if "EVAL_RO_PASSWORD" in _env_of(service or {})}
    assert holders == {"postgres"}


def test_a_go_service_waits_for_its_migration_and_no_removed_key_remains_local_timing_overrides():
    services = _all()
    assert _env_of(services["engagement"])["OUTBOX_POLL_INTERVAL"] == "500ms"
    for name in ("chat", "engagement", "order"):
        assert "OUTBOX_CLAIM_LOCK_SECONDS" not in _env_of(services[name]), name


def test_the_new_dead_letter_topics_are_created_locally_every_consumer_dlq_has_a_topic():
    created = TOPICS.read_text().split()
    for topic in (
        "analytics.events.dlq",
        "listing.events.analytics.dlq",
        "identity.events.dlq",
        "analytics.ga4-relay.dlq",
        "engagement.events.analytics.dlq",
        "engagement.events.order.dlq",
        "order.events.payment-settlement.dlq",
        "listing.events.dlq",
        "chat.events.dlq",
        "order.events.dlq",
        "payment.events.dlq",
        "payment.events.notification.dlq",
        "search-indexer.listing.events.dlq",
        "search-indexer.order.events.dlq",
        "search-indexer.engagement.events.dlq",
    ):
        assert topic in created, topic
