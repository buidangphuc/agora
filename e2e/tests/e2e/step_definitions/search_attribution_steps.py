from __future__ import annotations

import re
import time
from typing import Any

from pytest_bdd import given, parsers, then, when

from src.constants import PageName
from src.pages import SearchPage
from tests.e2e.step_definitions.discovery_steps import _seed_indexed_listings
from tests.e2e.step_definitions.pdp_streaming_steps import _record_beacons
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

PLACEMENT = "search_results"
HEX32 = re.compile(r"^[0-9a-f]{32}$")
MODEL = re.compile(r"^(lexical|semantic|hybrid)(\+rerank)?@\S+$")


def _bag(world: World) -> dict[str, Any]:
    return s.ctx(world).extra.setdefault("sa", {})


def _page(world: World) -> SearchPage:
    return world.get_page(PageName.SEARCH)  # type: ignore[return-value]


@given(parsers.parse("{count:d} listings are indexed under one keyword for the search page"))
def seed_for_page(world: World, count: int) -> None:
    _bag(world)["keyword"] = _seed_indexed_listings(world, count, "zsa")


def _search_beacons(world: World, kind: str, start: int = 0) -> list[dict]:
    return [
        b
        for b in world.state.extra["beacons"][start:]
        if b.get("type") == kind and b.get("placementId") == PLACEMENT
    ]


def _wait_beacon(world: World, kind: str, start: int = 0) -> list[dict]:
    deadline = time.monotonic() + 20
    while time.monotonic() < deadline:
        found = _search_beacons(world, kind, start)
        if found:
            return found
        world.page.wait_for_timeout(500)
    return []


def _open_recording(world: World, query: str, **params: str) -> None:
    _record_beacons(world)
    page = _page(world)
    page.open_query(query, **params)
    page.scroll_first_result_into_view()


@when("the buyer opens the search results for that keyword recording the beacons")
def open_recording(world: World) -> None:
    _open_recording(world, _bag(world)["keyword"])
    _bag(world)["first"] = _wait_beacon(world, "impression")


@when("the buyer clicks the first search result")
def click_first(world: World) -> None:
    _page(world).open_first_result()
    _bag(world)["clicks"] = _wait_beacon(world, "click")


@then(
    "the search_results impression beacons and the click beacon carry one 32 hex impression_id, "
    'one model_version and placement_id "search_results"'
)
def beacons_carry_identity(world: World) -> None:
    bag = _bag(world)
    impressions, clicks = bag["first"], bag["clicks"]
    assert impressions, f"no search_results impression beacon: {world.state.extra['beacons']}"
    assert clicks, f"no search_results click beacon: {world.state.extra['beacons']}"
    every = impressions + clicks
    ids = {b.get("impressionId") for b in every}
    models = {b.get("modelVersion") for b in every}
    assert len(ids) == 1 and HEX32.match(str(next(iter(ids)))), ids
    assert len(models) == 1 and MODEL.match(str(next(iter(models)))), models
