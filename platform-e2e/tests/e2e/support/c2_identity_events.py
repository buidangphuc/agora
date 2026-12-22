"""Helpers for the session-revocation denylist-expiry scenario (area c2).

Publishes a `platform.identity.v1.SessionRevoked` EventEnvelope to the real
`identity.events` topic (hand-encoded protobuf, like tracking_flow's decoder) and reads the
gateway's `gateway_revocation_denylist_size` gauge through the stack's Prometheus.
"""

from __future__ import annotations

import os

TOPIC = "identity.events"


def _varint(n: int) -> bytes:
    out = bytearray()
    while True:
        b = n & 0x7F
        n >>= 7
        if n:
            out.append(b | 0x80)
        else:
            out.append(b)
            return bytes(out)


def _ld(field: int, data: bytes) -> bytes:
    return _varint(field << 3 | 2) + _varint(len(data)) + data


def _timestamp(epoch_s: float) -> bytes:
    secs = int(epoch_s)
    return _varint(1 << 3 | 0) + _varint(secs)


def prometheus_url() -> str:
    return os.getenv("PROMETHEUS_URL", "http://localhost:9090").rstrip("/")
