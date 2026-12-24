"""Gateway principal log fingerprint steps (gateway-principal-log-fingerprint).

Requests are made over plain Connect JSON with a fresh X-Request-Id; the matching
`edge.request` line is read back from the gateway container log (`docker logs`).
"""

from __future__ import annotations


import httpx

from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support.world import World

LISTING_ROUTE = "/platform.listing.v1.ListingService/ListCategories"
LOG_WAIT_S = 15.0


def _x(world: World) -> dict:
    return world.state.extra












def _call(token: str | None, request_id: str) -> httpx.Response:
    return pe.post_json(LISTING_ROUTE, {}, token=token, headers={"X-Request-Id": request_id})














