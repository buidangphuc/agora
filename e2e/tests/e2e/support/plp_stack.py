"""Stack access for port-payment-ledger-integrity (area plp-pay).

Container and image names come from the environment with the local compose defaults
(project `agora`: containers `agora-<unit>-1`, images `agora-<unit>:local`):

    PLP_<SVC>_CONTAINER / PLP_<SVC>_IMAGE   e.g. PLP_PAYMENT_CONTAINER
    PLP_POSTGRES_CONTAINER                  default agora-postgres-1
    PLP_REDPANDA_CONTAINER                  default agora-redpanda-1
"""

from __future__ import annotations

import os
import subprocess

from config.settings import get_settings

_DOCKER_TIMEOUT_S = 90


def _key(service: str) -> str:
    return service.upper().replace("-", "_")


def container_name(service: str) -> str:
    """Compose container of `payment` etc. (default `agora-payment-1`)."""
    return os.getenv(f"PLP_{_key(service)}_CONTAINER", f"agora-{service}-1")


def postgres_container() -> str:
    return os.getenv("PLP_POSTGRES_CONTAINER", "agora-postgres-1")


def redpanda_container() -> str:
    return os.getenv("PLP_REDPANDA_CONTAINER", "agora-redpanda-1")


def stack_network() -> str:
    return os.getenv("STACK_NETWORK", "agora_default")


def docker(*args: str, check: bool = True, timeout: int = _DOCKER_TIMEOUT_S):
    return subprocess.run(
        ["docker", *args], capture_output=True, text=True, timeout=timeout, check=check
    )


# ── payment_db through psql ──────────────────────────────────────────────
def psql(sql: str, check: bool = True) -> subprocess.CompletedProcess[str]:
    """Run one statement in payment_db as the superuser (rows as `a|b|c`, no headers)."""
    return docker(
        "exec", postgres_container(), "psql", "-U", "postgres", "-d", "payment_db",
        "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
        check=check,
    )  # fmt: skip


def sql_lit(value: str) -> str:
    return "'" + value.replace("'", "''") + "'"


# ── rpk on the redpanda container ────────────────────────────────────────
def rpk(*args: str, check: bool = True, timeout: int = 60) -> subprocess.CompletedProcess[str]:
    return docker("exec", redpanda_container(), "rpk", *args, check=check, timeout=timeout)


# ── Kafka records through confluent-kafka (bytes kept verbatim) ──────────
def _brokers() -> str:
    return get_settings().kafka_brokers


def produce(topic: str, key: bytes, value: bytes, headers: list[tuple[str, bytes]] | None = None):
    from confluent_kafka import Producer

    p = Producer({"bootstrap.servers": _brokers()})
    p.produce(topic, key=key, value=value, headers=headers or None)
    left = p.flush(20)
    assert left == 0, f"{left} record(s) not delivered to {topic}"
