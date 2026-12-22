"""Steps for search/listing_stock_lookup.feature (change search-listing-stock-lookup)."""

from __future__ import annotations

import time
import uuid
from typing import Any

import httpx
from pytest_bdd import then, when

from config.settings import get_settings
from tests.e2e.flows import listing_stock_support as lsl
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

LATENCY_CALLS = 200
GATEWAY_PATHS = [
    "/platform.search.v1.SearchService/GetListingStock",
    "/platform.search.v1.SearchService/GetListingStock/",
]


def _state(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("lsl", {})


def _ids(world: World, *labels: str) -> list[str]:
    return [s.listing(world, label).id for label in labels]


def _ok(code: str, body: Any) -> Any:
    assert code == "ok", f"GetListingStock failed with {code}: {body}"
    return body


def _create(world: World, label: str, stock: int) -> None:
    s.create_listing(world, label, stock=stock)


def _fresh_id() -> str:
    return str(uuid.uuid4())


# ── givens ───────────────────────────────────────────────────────────────


# ── whens ────────────────────────────────────────────────────────────────
@when(
    "a client sends an HTTP request to the gateway for any path derived from SearchService/GetListingStock"
)
def call_gateway(world: World) -> None:
    st = _state(world)
    gateway = get_settings().gateway_url
    st["gw_started"] = lsl.now()
    results = []
    for path in GATEWAY_PATHS:
        request_id = uuid.uuid4().hex
        resp = httpx.post(
            gateway + path,
            json={"listingIds": [_fresh_id()]},
            headers={"Content-Type": "application/json", "X-Request-Id": request_id},
            timeout=30.0,
        )
        results.append((path, resp.status_code, resp.text[:200], request_id))
    st["gateway"] = results


# ── thens ────────────────────────────────────────────────────────────────
@then("the gateway answers HTTP 404 or 501 for every path")
def check_gateway_not_exposed(world: World) -> None:
    for path, status, text, _ in _state(world)["gateway"]:
        assert status in (404, 501), f"{path}: expected HTTP 404 or 501, got {status}: {text}"


@then("team-search records no GetListingStock call")
def check_no_call_recorded(world: World) -> None:
    time.sleep(1.0)
    calls = lsl.search_calls_after(_state(world)["gw_started"])
    assert (
        not calls
    ), f"team-search logged a {lsl.METHOD} call after the gateway request: {calls[-3:]}"
