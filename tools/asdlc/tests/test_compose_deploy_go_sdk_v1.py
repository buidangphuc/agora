"""Task 1.1.1 of deploy-go-sdk-v1: local compose after the go-sdk v1 migration.

Scenarios: A Go service waits for its migration and no
removed key remains; The gateway listens on GRPC_PORT; The relay block sets its gRPC port and
environment; The new dead-letter topics are created locally; The compose file parses.
"""

from __future__ import annotations

import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
sys.path.insert(0, str(Path(__file__).resolve().parent))
import compose_units  # noqa: E402
import units  # noqa: E402

COMPOSE = ROOT / "infra/compose/services.yaml"
BASE_COMPOSE = ROOT / "compose.yaml"
TOPICS = ROOT / "infra/compose/topics.txt"

MAP = units.load(ROOT)
DB_SERVICES = compose_units.db_services(MAP)
GO_BLOCKS = compose_units.go_services(MAP)
REMOVED_KEYS = [
    "KAFKA_ENABLED",
    "OUTBOX_ENABLED",
    "DATABASE_ENABLED",
    "FEATURE_FLAGS_ENABLED",
    "HTTP_PORT",
    "GA4_RELAY_PROBE_PORT",
    "GA4_EXPORT_SOURCE",
    "EDGE_REFLECTION_ENABLED",
    "IDENTITY_CONSUMER_ENABLED",
    "MOCK_PAYMENTS",
    "PAYMENT_SETTLEMENT_CONSUMER_ENABLED",
    "OUTBOX_MAX_ATTEMPTS",
    "OUTBOX_CLAIM_LOCK_SECONDS",
    "FEATURE_FLAGS_EVAL_TIMEOUT_MS",
    "UPSTREAM_CALL_TIMEOUT_SECONDS",
    "ENGAGEMENT_OUTBOX_RELAY_INTERVAL",
]


def _services() -> dict:
    return yaml.safe_load(COMPOSE.read_text())["services"]


def _env(svc: dict) -> dict:
    env = svc.get("environment") or {}
    if isinstance(env, dict):
        return {k: str(v) for k, v in env.items()}
    out = {}
    for item in env:
        k, _, v = item.partition("=")
        out[k] = v
    return out


def _depends(svc: dict) -> dict:
    dep = svc.get("depends_on") or {}
    if isinstance(dep, dict):
        return {k: (v or {}).get("condition") for k, v in dep.items()}
    return {k: None for k in dep}


def test_go_services_depend_on_migrate_and_carry_no_removed_key():
    services = _services()
    assert compose_units.absent(GO_BLOCKS, services) == []
    for s in DB_SERVICES:
        dep = _depends(services[s])
        assert dep.get(f"{s}-migrate") == "service_completed_successfully", s
    indexer = services["search-indexer"]
    assert _depends(indexer).get("search-migrate") == "service_completed_successfully"
    for name in GO_BLOCKS:
        env = _env(services[name])
        present = [k for k in REMOVED_KEYS if k in env]
        assert not present, (name, present)
    indexer_env = _env(indexer)
    assert indexer_env.get("DATABASE_URL", "").startswith("postgres://search_app:")


def test_go_services_depend_on_migrate_and_carry_no_removed_key_overrides():
    services = _services()
    assert _env(services["engagement"])["LOG_KEY_FP_SECRET"] == "local-e2e-log-key-fp-secret"
    assert _env(services["order"])["LOG_KEY_FP_SECRET"] == "local-dev-key-fp-secret"
    assert _env(services["payment"])["MOCK_DATA"] == "payment-provider"
    assert _env(services["notification"])["MOCK_DATA"] == "mail"
    assert "identity.events.notification-mail.dlq" in TOPICS.read_text().split()
    domain_dep = _depends(services["listing"])
    assert domain_dep.get("redpanda") == "service_healthy"
    assert "redpanda-init" in domain_dep


def test_go_services_enable_reflection_locally():
    services = _services()
    for name in GO_BLOCKS:
        env = _env(services[name])
        want = None if name == "gateway" else "true"
        assert env.get("GRPC_REFLECTION_ENABLED") == want, name
        assert env.get("ENV") == "local", name


def test_gateway_uses_grpc_port():
    gw = _services()["gateway"]
    env = _env(gw)
    assert env["GRPC_PORT"] == "8080"
    assert env["ENV"] == "local"
    assert "HTTP_PORT" not in env
    assert "EDGE_REFLECTION_ENABLED" not in env
    assert "8080:8080" in [str(p) for p in gw["ports"]]


def test_relay_sets_grpc_port_and_env():
    env = _env(_services()["ga4-relay"])
    assert env["GRPC_PORT"] == "50059"
    assert env["ENV"] == "local"
    assert env["GRPC_REFLECTION_ENABLED"] == "true"
    assert "GA4_RELAY_PROBE_PORT" not in env


def test_redpanda_init_creates_new_dlq_topics():
    topics = TOPICS.read_text().split()
    for topic in ("analytics.events.dlq", "listing.events.analytics.dlq", "identity.events.dlq"):
        assert topic in topics, topic


def test_compose_config_parses():
    result = subprocess.run(
        ["docker", "compose", "-f", str(BASE_COMPOSE), "-f", str(COMPOSE), "config", "-q"],
        cwd=ROOT,
        capture_output=True,
        text=True,
        check=False,
    )
    assert result.returncode == 0, result.stderr
