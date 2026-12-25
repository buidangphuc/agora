"""Compose environment of the Go services.

referral serves SharingService too (ADR-0022): one compose service, one database, one erasure dead-letter topic.
"""

from __future__ import annotations

from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[3]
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
    assert env["DATABASE_URL"].startswith("postgres://referral_svc:")
    assert env["GRPC_PORT"] == "50062"
    assert env["ENV"] == "local"


def test_sharing_runs_inside_referral():
    topics = TOPICS.read_text().split()
    services = yaml.safe_load(COMPOSE.read_text())["services"]
    assert not [name for name in services if "sharing" in name]
    assert "UPSTREAM_SHARING_ADDR" not in _env_of(services["gateway"])
    assert "identity.events.sharing.dlq" not in topics
    assert "identity.events.referral.dlq" in topics


REQUIRED_UPSTREAMS = {
    "listing": ["UPSTREAM_AUDIT_ADDR", "UPSTREAM_AI_ADDR"],
    "engagement": ["UPSTREAM_ORDER_ADDR", "UPSTREAM_AUDIT_ADDR", "UPSTREAM_IDENTITY_ADDR"],
    "chat": ["UPSTREAM_LISTING_ADDR", "UPSTREAM_IDENTITY_ADDR"],
    "identity": ["UPSTREAM_AUDIT_ADDR"],
    "notification": ["UPSTREAM_LISTING_ADDR", "UPSTREAM_IDENTITY_ADDR"],
    "order": [
        "UPSTREAM_LISTING_ADDR",
        "UPSTREAM_IDENTITY_ADDR",
        "UPSTREAM_PROMOTION_ADDR",
        "UPSTREAM_AUDIT_ADDR",
    ],
    "payment": ["UPSTREAM_ORDER_ADDR", "UPSTREAM_AUDIT_ADDR"],
    "promotion": ["UPSTREAM_LISTING_ADDR", "UPSTREAM_AUDIT_ADDR"],
    "verification": ["UPSTREAM_AUDIT_ADDR"],
    "search-indexer": ["UPSTREAM_AI_ADDR"],
}
GO_SERVICES = [
    "chat",
    "verification",
    "search",
    "search-indexer",
    "audit",
    "notification",
    "promotion",
    "payment",
    "engagement",
    "listing",
    "order",
    "identity",
    "referral",
    "gateway",
    "analytics",
    "ga4-relay",
]


def _all() -> dict:
    return yaml.safe_load(COMPOSE.read_text())["services"]


def _env_of(svc: dict) -> dict:
    env = svc.get("environment") or {}
    if isinstance(env, dict):
        return {k: str(v) for k, v in env.items()}
    return dict(item.partition("=")[::2] for item in env)


def test_a_go_service_waits_for_its_migration_and_no_removed_key_remains_required_upstreams_set():
    services = _all()
    for name, keys in REQUIRED_UPSTREAMS.items():
        env = _env_of(services[name])
        for key in keys:
            assert env.get(key), (name, key)


def test_a_go_service_waits_for_its_migration_and_no_removed_key_remains_every_go_service_has_env():
    services = _all()
    for name in GO_SERVICES:
        assert _env_of(services[name]).get("ENV") == "local", name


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


def test_a_migrate_service_runs_the_service_image_with_the_migrate_subcommand():
    services = _all()
    jobs = [name for name in services if name.endswith("-migrate")]
    assert len(jobs) > 10
    for name in jobs:
        assert services[name]["image"] == services[name.removesuffix("-migrate")]["image"], name
        assert services[name]["command"] == ["migrate", "up"], name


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
        "search-indexer.listing.events.dlq",
        "search-indexer.order.events.dlq",
        "search-indexer.engagement.events.dlq",
    ):
        assert topic in created, topic
