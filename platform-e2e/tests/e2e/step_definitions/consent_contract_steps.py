"""Consent-aware TrackingEvent contract + GetChannelFunnel authz (ga4-consent-contract).

Old-producer path: a beacon sent with no `agora_consent` cookie and no GA client id must reach
the warehouse unchanged, and on the wire fields 25/26 must read as "no GA id, consent denied".
Field numbers (spec): TrackingEvent.ga_client_id = 25, consent = 26; ConsentState analytics=1,
marketing=2, personalization=3, version=4. The GetChannelFunnel scenarios stay red until
add-ga4-export-import serves the RPC. Login steps live in common_steps.
"""

from __future__ import annotations

from datetime import datetime, timezone
from typing import Any

import httpx

from tests.e2e.flows.tracking_flow import _fields
from tests.e2e.step_definitions.seller_analytics_access_steps import (
    signed_in_seller,  # noqa: F401  (Given a signed-in seller)
)
from tests.e2e.support.world import World

_CONSENT = 26
_FUNNEL = "/platform.analytics.v1.AnalyticsQueryService/GetChannelFunnel"


def _x(world: World) -> dict:
    return world.state.extra


def _payload_fields(raw: bytes) -> list[tuple[int, int, Any]]:
    """Fields of the TrackingEvent payload (EventEnvelope field 7)."""
    for number, wire, value in _fields(bytes(raw)):
        if number == 7 and wire == 2:
            return _fields(bytes(value))  # type: ignore[arg-type]
    raise AssertionError("envelope has no payload (field 7)")


# ── old producer path ────────────────────────────────────────────────────
# ── GetChannelFunnel ─────────────────────────────────────────────────────
def _ts(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _call(world: World, body: dict) -> httpx.Response:
    return world.service_factory.analytics.send("POST", _FUNNEL, json_body=body)


def _total(resp: httpx.Response, field: str) -> int:
    return sum(int(r.get(field, 0)) for r in resp.json().get("rows", []))
