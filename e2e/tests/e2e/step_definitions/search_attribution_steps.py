from __future__ import annotations

import re
import time
import uuid
from typing import Any

import httpx
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import PageName
from src.pages import SearchPage
from tests.e2e.step_definitions.discovery_steps import _seed_indexed_listings
from tests.e2e.step_definitions.pdp_streaming_steps import _record_beacons
from tests.e2e.support import adq_support as adq
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import roe_support as roe
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

REPORT = "/platform.analytics.v1.AnalyticsQueryService/GetSearchPerformance"
PLACEMENT = "search_results"
HEX32 = re.compile(r"^[0-9a-f]{32}$")
MODEL = re.compile(r"^(lexical|semantic|hybrid)(\+rerank)?@\S+$")
POLL_S = 60.0
HOLD_S = 8.0
BASE = get_settings().base_url.rstrip("/")


def _bag(world: World) -> dict[str, Any]:
    return s.ctx(world).extra.setdefault("sa", {})


def _page(world: World) -> SearchPage:
    return world.get_page(PageName.SEARCH)  # type: ignore[return-value]


def _kw(world: World) -> str:
    return s.ctx(world).keyword


def _search(world: World, **kw: Any) -> httpx.Response:
    token = kw.pop("token", None)
    query = kw.pop("query", _kw(world))
    token = token if token is not None else s.buyer_of(world).token
    resp = s.search(query, token=token, **kw)
    assert resp.status_code == 200, f"SearchListings {resp.status_code}: {resp.text[:300]}"
    return resp


def _fresh_model(tag: str) -> str:
    return f"e2e-sa-{uuid.uuid4().hex[:8]}-{tag}@v1"


def _report(token: str | None, window_hours: int | None = 1) -> httpx.Response:
    body = {} if window_hours is None else {"windowHours": window_hours}
    return pe.post_json(REPORT, body, token, timeout=30)


def _poll(token: str, until, what: str) -> dict[str, Any]:
    deadline = time.monotonic() + POLL_S
    last: Any = None
    while time.monotonic() < deadline:
        resp = _report(token)
        assert resp.status_code == 200, f"{what}: {resp.status_code} {resp.text[:300]}"
        last = resp.json()
        if until(last):
            return last
        time.sleep(2.0)
    raise AssertionError(f"{what}: never satisfied within {POLL_S:.0f}s, last={last!r}")


def _ids(prefix: str) -> dict[str, str]:
    return {"imp": roe.unique(f"{prefix}-imp"), "anon": roe.unique(f"{prefix}-anon")}


def _beacon(kind: str, listing: str, ids: dict[str, str], model: str, placement: str = PLACEMENT):
    return roe.beacon(
        kind,
        listing_id=listing,
        anonymous_id=ids["anon"],
        impression_id=ids["imp"],
        placement_id=placement,
        model_version=model,
    )


@when("a buyer searches for that keyword through the gateway")
def search_default(world: World) -> None:
    _bag(world)["resp"] = _search(world)


@when("a caller with no principal searches for that keyword through the gateway")
def search_anonymous(world: World) -> None:
    resp = s.search(_kw(world))
    assert resp.status_code == 200, f"{resp.status_code}: {resp.text[:300]}"
    _bag(world)["resp"] = resp


@then("the response request_id matches 32 lowercase hex characters")
def request_id_shape(world: World) -> None:
    rid = _bag(world)["resp"].json().get("requestId", "")
    assert HEX32.match(rid), f"request_id {rid!r}"


@then("the response carries a valid request_id and model_version")
def request_and_model(world: World) -> None:
    body = _bag(world)["resp"].json()
    assert HEX32.match(body.get("requestId", "")), body.get("requestId")
    assert MODEL.match(body.get("modelVersion", "")), body.get("modelVersion")


@given("the seeded admin for search performance")
def seeded_admin(world: World) -> None:
    _bag(world)["admin"] = adq.admin_token(world)


@when("a visitor posts a search_results impression under a fresh model version")
def post_one_impression(world: World) -> None:
    bag = _bag(world)
    bag["model"] = _fresh_model("hybrid")
    roe.post([_beacon("impression", roe.unique("listing"), _ids("gw"), bag["model"])])


@then(
    'every row of the admin\'s search performance report has placement_id "search_results" and '
    "the fresh model version has a row"
)
def rows_are_search_results(world: World) -> None:
    bag = _bag(world)
    report = _poll(
        bag["admin"], lambda r: bool(roe.row(r, PLACEMENT, bag["model"])), "search performance"
    )
    wrong = [r for r in report.get("rows", []) if r.get("placementId") != PLACEMENT]
    assert not wrong, wrong


@then("the gateway answers HTTP 400 with code invalid_argument for search performance")
def invalid_argument(world: World) -> None:
    resp = _bag(world)["resp"]
    assert resp.status_code == 400, f"{resp.status_code}: {resp.text[:300]}"
    assert resp.json().get("code") == "invalid_argument", resp.text[:300]


@when(
    "a visitor posts 10 item impressions and 2 clicks under one model version and 10 item "
    "impressions and 1 click under another"
)
def post_ctr(world: World) -> None:
    bag = _bag(world)
    bag["a"], bag["b"] = _fresh_model("hybrid"), _fresh_model("lexical")
    for model, clicks in ((bag["a"], 2), (bag["b"], 1)):
        ids = _ids("ctr")
        listings = [roe.unique("listing") for _ in range(10)]
        roe.post([_beacon("impression", lid, ids, model) for lid in listings])
        roe.post([_beacon("click", lid, ids, model) for lid in listings[:clicks]])


@then(
    "the admin's search performance report has a row with ctr 0.2 for the first and ctr 0.1 for "
    "the second"
)
def ctr_rows(world: World) -> None:
    bag = _bag(world)

    def ready(r: dict[str, Any]) -> bool:
        return (
            roe.num(roe.row(r, PLACEMENT, bag["a"]), "clicks") >= 2
            and roe.num(roe.row(r, PLACEMENT, bag["b"]), "clicks") >= 1
        )

    report = _poll(bag["admin"], ready, "ctr rows")
    a, b = roe.row(report, PLACEMENT, bag["a"]), roe.row(report, PLACEMENT, bag["b"])
    assert abs(float(a.get("ctr", 0)) - 0.2) < 1e-9, a
    assert abs(float(b.get("ctr", 0)) - 0.1) < 1e-9, b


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
