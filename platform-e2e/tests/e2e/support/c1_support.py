"""Stack helpers for the c1 e2e track (delivery hardening, shipment events, cockpit).

Kafka/consumer-group inspection goes through `rpk` inside the redpanda container, and
fault injection through the docker CLI (the runner shares the host with the compose
stack), like `tests/e2e/flows/stack_flow.py`.
"""

from __future__ import annotations

import os
import subprocess
import time

_DOCKER_TIMEOUT_S = 90


def redpanda_container() -> str:
    return os.getenv("REDPANDA_CONTAINER", "agora-redpanda-1")


def identity_container() -> str:
    return os.getenv("IDENTITY_CONTAINER", "agora-team-identity-svc")


def notification_container() -> str:
    return os.getenv("NOTIFICATION_CONTAINER", "agora-team-notification-svc")


def docker(*args: str, check: bool = True) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        ["docker", *args],
        check=check,
        capture_output=True,
        text=True,
        timeout=_DOCKER_TIMEOUT_S,
    )


def rpk(*args: str, check: bool = True) -> subprocess.CompletedProcess[str]:
    return docker("exec", redpanda_container(), "rpk", *args, check=check)


def wait_kafka_ready(timeout_s: float = 90.0) -> None:
    """Block until redpanda reports a healthy cluster."""
    deadline = time.monotonic() + timeout_s
    last = "no response"
    while time.monotonic() < deadline:
        out = rpk("cluster", "health", check=False)
        last = (out.stdout or out.stderr).strip()
        for line in out.stdout.splitlines():
            if line.startswith("Healthy:") and "true" in line:
                return
        time.sleep(1)
    raise TimeoutError(f"redpanda not healthy within {timeout_s}s ({last})")
