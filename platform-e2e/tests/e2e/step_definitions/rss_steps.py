"""Steps for recs-serving-safeguards (area rss-e2e), through the gateway and the storefront.

Destructive scenarios save every Redis key they write and restore it exactly in teardown; the
Redis outage restores the container and waits until team-ai serves a real model again.
"""

from __future__ import annotations

import json
import time

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import PageName, timeouts
from tests.e2e.step_definitions.pdp_streaming_steps import _record_beacons
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import rss_support as rss
from tests.e2e.support.world import World

ROW = "[data-recs-request-id]"


def _x(world: World) -> dict:
    return world.state.extra.setdefault("rss", {})


# ── Redis outage ─────────────────────────────────────────────────────────
@when(
    "the Redis used by team-ai is stopped and a buyer requests homepage recommendations through the gateway"
)
def rss_redis_outage(world: World) -> None:
    def settle() -> None:
        rss.compose("start", "redis")
        pe.wait_healthy(rss.REDIS_CONTAINER, 120)
        rss.await_serving_again(world)

    world.add_cleanup(settle)
    rss.compose("stop", "redis")
    # A call may still be answered from the 5 s pointer memo; every answer must be OK, and the
    # response must settle on the fallback.
    _x(world)["response"] = rss.await_recommend(
        world,
        lambda r: str(r.get("modelVersion", "")).startswith(rss.FALLBACK_PREFIX),
        "Recommend did not answer OK with serving-fallback while Redis is down",
        timeout_s=15,
    )


@then(parsers.parse('the call succeeds with a model_version that starts with "{prefix}"'))
def rss_call_succeeds_with_version(world: World, prefix: str) -> None:
    assert str(_x(world)["response"].get("modelVersion", "")).startswith(prefix), _x(world)[
        "response"
    ]


# ── Cold start ───────────────────────────────────────────────────────────
# ── Attribution through the gateway ──────────────────────────────────────
# ── Online features ──────────────────────────────────────────────────────
# ── Storefront attribution ───────────────────────────────────────────────
@when("a buyer opens the homepage and its recommendation row is shown")
def rss_open_home_with_row(world: World) -> None:
    listing = world.state.listing
    assert listing and listing.listing_id, "no seeded listing in state"
    serving = rss.keys(world, rss.SERVING_DB)
    prefix = rss.serving_prefix(serving)
    serving.remove(f"{prefix}:ranker")
    own = rss.ids(rss.recommend(world, 10))
    wanted = [listing.listing_id, *[i for i in own if i != listing.listing_id]][:10]
    serving.put(
        f"{prefix}:user:{rss.buyer_id(world)}",
        json.dumps(
            [{"listing_id": i, "score": 10.0 - n, "visible": True} for n, i in enumerate(wanted)]
        ),
    )
    # The pointer is memoised by team-ai: wait until the buyer's own list is what is served.
    rss.await_recommend(world, lambda r: rss.ids(r)[:1] == wanted[:1], "seeded list not served")
    beacons = _record_beacons(world)
    world.navigate_to(PageName.HOME)
    row = world.page.locator(ROW).first
    expect(row).to_be_visible(timeout=timeouts.LONG)
    _x(world)["request_id"] = row.get_attribute("data-recs-request-id")
    row.scroll_into_view_if_needed()
    deadline = time.monotonic() + 20
    while time.monotonic() < deadline and not any(
        b.get("type") == "impression" and b.get("placementId") == "home_feed" for b in beacons
    ):
        world.page.wait_for_timeout(500)


@then(
    'the impression beacons of that row carry an impressionId equal to the request_id the storefront received, and placementId "home_feed"'
)
def rss_beacons_carry_request_id(world: World) -> None:
    request_id = _x(world)["request_id"]
    assert request_id, "the recommendation row carries no data-recs-request-id"
    beacons = [
        b
        for b in world.state.extra["beacons"]
        if b.get("type") == "impression" and b.get("placementId") == "home_feed"
    ]
    assert beacons, f"no home_feed impression beacon in {world.state.extra['beacons']}"
    wrong = [b for b in beacons if b.get("impressionId") != request_id]
    assert not wrong, f"impressionId is not the server request id {request_id}: {wrong}"
