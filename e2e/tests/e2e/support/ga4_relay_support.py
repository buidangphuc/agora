"""Support for the GA4 server-side purchase relay e2e (change add-ga4-purchase-relay).

Black box. The relay consumes `order.events` (OrderPaidEvent) and `analytics.events`
(TrackingEvent), both fed by the real services, and posts to a GA4 Measurement Protocol endpoint.
The test owns that endpoint: an in-process mock HTTP server records every request, so nothing
reaches Google. The relay under test must be deployed with

    GA4_ENDPOINT=http://host.docker.internal:<GA4_MOCK_PORT>/mp/collect
    GA4_API_SECRET / GA4_MEASUREMENT_ID set

The buyer -> GA client id mapping has no RPC; it is read from a copy of the relay's DuckDB file.

Knobs (env): GA4_MOCK_PORT (18120), GA4_RELAY_CONTAINER (agora-ga4-relay-1),
GA4_RELAY_GRPC_ADDR (localhost:50059, the relay's only listener: gRPC health, reflection on locally).
`envelope`, `f_*` and `produce` encode and send records by hand for the warehouse scenarios.
"""

from __future__ import annotations

import json
import os
import subprocess
import threading
import time
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any
from urllib.parse import parse_qs, urlparse

from config.settings import get_settings
from tests.e2e.support import tii_support as tii

TRACKING_TYPE = "platform.analytics.v1.TrackingEvent"
MOCK_PORT = int(os.getenv("GA4_MOCK_PORT", "18120"))
MOCK_PATH = "/mp/collect"


def relay_container() -> str:
    return os.getenv("GA4_RELAY_CONTAINER", "agora-ga4-relay-1")


def relay_grpc_addr() -> str:
    return os.getenv("GA4_RELAY_GRPC_ADDR", "localhost:50059")


def health_check(addr: str, service: str = "") -> str:
    """grpc.health.v1.Health/Check status ("SERVING", ...) or "UNREACHABLE: <reason>"; empty service = overall."""
    res = subprocess.run(
        ["grpcurl", "-plaintext", "-max-time", "5", "-d", json.dumps({"service": service}),
         addr, "grpc.health.v1.Health/Check"],
        capture_output=True, text=True, timeout=30,
    )  # fmt: skip
    if res.returncode != 0:
        return f"UNREACHABLE: {(res.stderr or res.stdout).strip()[:300]}"
    return str(json.loads(res.stdout).get("status", "UNKNOWN"))


def uid(prefix: str) -> str:
    return f"{prefix}-{uuid.uuid4().hex[:10]}"


# ── protobuf encoding ────────────────────────────────────────────────────
def _varint(n: int) -> bytes:
    n &= (1 << 64) - 1
    out = bytearray()
    while True:
        b = n & 0x7F
        n >>= 7
        if n:
            out.append(b | 0x80)
        else:
            out.append(b)
            return bytes(out)


def _tag(number: int, wire: int) -> bytes:
    return _varint((number << 3) | wire)


def f_varint(number: int, value: int) -> bytes:
    return _tag(number, 0) + _varint(value) if value else b""


def f_bytes(number: int, value: bytes | str) -> bytes:
    raw = value.encode() if isinstance(value, str) else value
    return _tag(number, 2) + _varint(len(raw)) + raw if raw else b""


def envelope(type_name: str, payload: bytes, principal_id: str = "") -> bytes:
    principal = f_bytes(1, principal_id) + f_varint(2, 2 if principal_id else 1)
    return (
        f_bytes(1, str(uuid.uuid4()))
        + f_bytes(2, type_name)
        + f_bytes(4, principal)
        + f_bytes(7, payload)
    )


# ── Kafka ────────────────────────────────────────────────────────────────
def produce(topic: str, key: str, value: bytes) -> None:
    """Produce one record and wait for its delivery report; raises on a broker error."""
    from confluent_kafka import Producer

    errors: list[Any] = []
    p = Producer({"bootstrap.servers": get_settings().kafka_brokers})
    p.produce(topic, key=key, value=value, on_delivery=lambda err, _m: errors.append(err))
    p.flush(15)
    if not errors:
        raise RuntimeError(f"no delivery report for a record to {topic}")
    if errors[0] is not None:
        raise RuntimeError(f"produce to {topic} failed: {errors[0]}")


# ── GA4 MP mock ──────────────────────────────────────────────────────────
class Ga4Mock:
    """Records MP requests and answers 204."""

    def __init__(self) -> None:
        self.requests: list[dict[str, Any]] = []
        self._lock = threading.Lock()
        self._server: ThreadingHTTPServer | None = None

    def start(self) -> None:
        mock = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_a: Any) -> None:  # noqa: D401
                return

            def do_POST(self) -> None:  # noqa: N802
                length = int(self.headers.get("Content-Length") or 0)
                raw = self.rfile.read(length).decode("utf-8", "replace")
                url = urlparse(self.path)
                try:
                    body = json.loads(raw)
                except ValueError:
                    body = {}
                events = body.get("events") or []
                tx = ""
                for ev in events:
                    tx = (ev.get("params") or {}).get("transaction_id") or tx
                with mock._lock:
                    mock.requests.append(
                        {
                            "t": time.monotonic(),
                            "path": url.path,
                            "query": parse_qs(url.query),
                            "raw_url": self.path,
                            "raw": raw,
                            "body": body,
                            "order": tx,
                        }
                    )
                self.send_response(204)
                self.send_header("Content-Length", "0")
                self.end_headers()

        self._server = ThreadingHTTPServer(("0.0.0.0", MOCK_PORT), Handler)
        threading.Thread(target=self._server.serve_forever, daemon=True).start()

    def stop(self) -> None:
        if self._server is not None:
            self._server.shutdown()
            self._server.server_close()
            self._server = None

    def for_order(self, order_id: str) -> list[dict[str, Any]]:
        with self._lock:
            return [r for r in self.requests if r["order"] == order_id]

    def wait_for(self, order_id: str, count: int, timeout_s: float = 60.0) -> list[dict[str, Any]]:
        deadline = time.monotonic() + timeout_s
        while time.monotonic() < deadline:
            got = self.for_order(order_id)
            if len(got) >= count:
                return got
            time.sleep(0.25)
        return self.for_order(order_id)

    def quiet_for(self, order_id: str, quiet_s: float) -> list[dict[str, Any]]:
        """Requests for the order after no new one arrived for quiet_s (an 'exactly N' check)."""
        last, since = -1, time.monotonic()
        while time.monotonic() - since < quiet_s:
            n = len(self.for_order(order_id))
            if n != last:
                last, since = n, time.monotonic()
            time.sleep(0.25)
        return self.for_order(order_id)


# ── docker helpers ───────────────────────────────────────────────────────
def docker(*args: str, check: bool = True, timeout: int = 120) -> subprocess.CompletedProcess[str]:
    res = subprocess.run(["docker", *args], capture_output=True, text=True, timeout=timeout)
    if check and res.returncode != 0:
        raise RuntimeError(f"docker {' '.join(args)} failed: {res.stderr.strip()}")
    return res


def container_env(name: str) -> dict[str, str]:
    out = docker("inspect", name, "--format", "{{json .Config.Env}}").stdout
    env = {}
    for item in json.loads(out):
        k, _, v = item.partition("=")
        env[k] = v
    return env


def client_ids(user_ids: list[str]) -> dict[str, str]:
    rows = tii.warehouse_query(
        "SELECT buyer_id, client_id FROM ga4_relay_client_map WHERE list_contains(?, buyer_id)",
        [user_ids],
        container=relay_container(),
        path=container_env(relay_container())["DUCKDB_PATH"],
    )
    return dict(rows)


def wait_client_ids(user_ids: list[str], expected: dict[str, str], timeout_s: float = 60.0) -> None:
    deadline = time.monotonic() + timeout_s
    seen: dict[str, str] | None = None
    error: Exception | None = None
    while time.monotonic() < deadline:
        try:
            seen, error = client_ids(user_ids), None
            if seen == expected:
                return
        except Exception as exc:  # noqa: BLE001
            error = exc
        time.sleep(1.0)
    raise AssertionError(
        f"relay mapping is {seen!r} after {timeout_s:.0f}s, expected {expected!r} "
        f"(last error {error!r})"
    )
