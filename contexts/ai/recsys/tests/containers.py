from __future__ import annotations

import contextlib
import shutil
import socket
import subprocess
import threading
import uuid
from collections.abc import Iterator

import pytest

REDIS_IMAGE = "redis:7.4.11-alpine@sha256:d9436322172a5b482c187bf1f363d3c4fea086fcca6b9c8a94de8f0f39ed3193"
QDRANT_IMAGE = "qdrant/qdrant:v1.19.0-unprivileged@sha256:a0e04fe623cb064502cd869cefc1dc7ce359d8edd481063b5bd351c0a0a2c91e"  # noqa: E501
REDPANDA_IMAGE = "redpandadata/redpanda:v24.3.1@sha256:f2f8bb89f1a0747cc6f86440cb3a0916e981e136e1d72392bab179f73492fb0f"  # noqa: E501
START_SECONDS = 120


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


@contextlib.contextmanager
def _container(image: str, port: int, inner: int, ready: str, *command: str) -> Iterator[None]:
    if shutil.which("docker") is None:
        pytest.skip("needs Docker")
    name = f"recsys-test-{uuid.uuid4().hex[:12]}"
    subprocess.run(
        ["docker", "run", "-d", "--rm", "--name", name, "-p", f"127.0.0.1:{port}:{inner}", image, *command],
        check=True,
        capture_output=True,
        text=True,
    )
    try:
        logs = subprocess.Popen(
            ["docker", "logs", "-f", name], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True
        )
        watchdog = threading.Timer(START_SECONDS, logs.kill)
        watchdog.start()
        seen = []
        try:
            for line in logs.stdout:
                seen.append(line)
                if ready in line:
                    break
            else:
                raise RuntimeError(f"{image} did not start: {''.join(seen[-20:])}")
        finally:
            watchdog.cancel()
            logs.kill()
            logs.wait()
            logs.stdout.close()
        yield
    finally:
        subprocess.run(["docker", "stop", "-t", "2", name], check=False, capture_output=True)


@contextlib.contextmanager
def redis_server() -> Iterator[int]:
    port = free_port()
    with _container(REDIS_IMAGE, port, 6379, "Ready to accept connections"):
        yield port


@contextlib.contextmanager
def qdrant_server() -> Iterator[str]:
    port = free_port()
    with _container(QDRANT_IMAGE, port, 6333, "listening on 6333"):
        yield f"http://127.0.0.1:{port}"


@contextlib.contextmanager
def redpanda_without_topic_creation() -> Iterator[str]:
    port = free_port()
    with _container(
        REDPANDA_IMAGE,
        port,
        port,
        "Successfully started Redpanda!",
        "redpanda",
        "start",
        "--smp=1",
        "--memory=512M",
        "--overprovisioned",
        "--node-id=0",
        "--check=false",
        "--set",
        "redpanda.auto_create_topics_enabled=false",
        f"--kafka-addr=0.0.0.0:{port}",
        f"--advertise-kafka-addr=127.0.0.1:{port}",
    ):
        yield f"127.0.0.1:{port}"
