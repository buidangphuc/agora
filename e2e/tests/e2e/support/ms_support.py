"""Helpers for the modelserve contract scenarios (area ms).

The router and the TEI fake come from `e2e/compose/standing.yaml`; they are
reached on the host ports that overlay publishes:

    MODELSERVE_URL           default http://localhost:18100   the modelserve router
    TEI_FAKE_URL             default http://localhost:18110   the deterministic TEI / vLLM stand-in

The fake keeps a request log (`/_requests`), so "the router did not call the upstream" is observed
on the upstream itself, never inferred from the router's reply. Every text carries a per-run unique
word, so the router's Redis cache (shared across runs) can never serve a previous run's vector.
"""

from __future__ import annotations

import os
from typing import Any

import httpx

EMBED_DIM = 384


def router_url() -> str:
    return os.getenv("MODELSERVE_URL", "http://localhost:18100").rstrip("/")


def fake_url() -> str:
    return os.getenv("TEI_FAKE_URL", "http://localhost:18110").rstrip("/")




def fake_calls(contains: str, kind: str = "") -> list[dict[str, Any]]:
    """Requests the fake received whose raw body contains `contains` (optionally of one kind)."""
    params = {"contains": contains}
    if kind:
        params["kind"] = kind
    resp = httpx.get(fake_url() + "/_requests", params=params, timeout=15.0)
    resp.raise_for_status()
    return resp.json()["requests"]


