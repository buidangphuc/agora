"""Steps of frontend/buyer_sponsored_slots.feature (change buyer-sponsored-slots)."""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from tests.e2e.flows.oic_inv_flow import poll
from tests.e2e.support import buyer_sponsored_slots_support as sup
from tests.e2e.support.advertised_price_ui_support import sign_in_browser
from tests.e2e.support.world import World


@given(
    "a sponsored-slot seller with a sponsored listing and an organic listing in a seeded category"
)
def seller(world: World) -> None:
    sup.seed(world)


@given(
    parsers.parse(
        "the seller has an ACTIVE sponsored-slot campaign with bid {bid:d} and budget {budget:d}"
    )
)
def campaign(world: World, bid: int, budget: int) -> None:
    sup.create_campaign(world, bid, budget)


@given("both listings are searchable in that category")
def searchable(world: World) -> None:
    sup.wait_searchable(world)


def _track_beacons(world: World) -> None:
    st = sup.state(world)
    st["beacons"] = []
    world.page.on(
        "request",
        lambda req: st["beacons"].append(req.url) if sup.CLICK_PATH in req.url else None,
    )


def _open_search(world: World, token: str | None) -> None:
    st = sup.state(world)
    sign_in_browser(world, token)
    _track_beacons(world)
    url = f"{world.settings.base_url}/search?category={st['category']}"
    world.page.goto(url, wait_until="domcontentloaded")
    st["results_url"] = url


@when("a guest opens the search page of that category")
def guest_search(world: World) -> None:
    _open_search(world, None)


@when("a signed-in buyer opens the search page of that category")
def buyer_search(world: World) -> None:
    st = sup.state(world)
    st["buyer"] = sup.register_buyer(world)
    _open_search(world, st["buyer"])


@when("the same buyer opens the search page of that category again")
def buyer_search_again(world: World) -> None:
    _open_search(world, sup.state(world)["buyer"])


def _slot(world: World):
    return world.page.get_by_test_id("sponsored-slot").first


def _click_slot(world: World) -> None:
    for _ in range(3):
        if _slot(world).count():
            break
        world.page.reload(wait_until="load")
    link = _slot(world).locator('a[href^="/listing/"]').first
    expect(link).to_be_visible(timeout=timeouts.DEFAULT)
    link.click()


@when("the visitor clicks the sponsored slot")
def click_slot(world: World) -> None:
    _click_slot(world)


@then("the browser lands on the sponsored listing page")
def landed(world: World) -> None:
    listing = sup.state(world)["sponsored"]
    world.page.wait_for_url(re.compile(rf"/listing/{re.escape(listing)}"), timeout=timeouts.DEFAULT)


@then(
    parsers.parse("the sponsored-slot campaign reads spent {amount:d} once the click is recorded")
)
def spent_after_click(world: World, amount: int) -> None:
    last = {}

    def reached() -> bool:
        last["spent"] = sup.spent(world)
        return last["spent"] == amount

    assert poll(reached, timeout_s=15), f"spent never reached {amount}: {last}"


@then(
    parsers.re(
        r"the sponsored-slot campaign reads (?P<free>\d+) free clicks? and spent (?P<amount>\d+)"
    ),
    converters={"free": int, "amount": int},
)
def free_clicks(world: World, free: int, amount: int) -> None:
    last = {}

    def reached() -> bool:
        last.update(sup.campaign(world))
        return int(last.get("unbilledClicks", 0)) == free

    assert poll(reached, timeout_s=15), f"free clicks never reached {free}: {last}"
    assert int(last.get("spent", 0)) == amount, last


@then(parsers.parse("the sponsored-slot campaign still reads spent {amount:d}"))
def spent_still(world: World, amount: int) -> None:
    world.page.wait_for_load_state("load")
    assert sup.spent(world) == amount


@then("the browser sent no click beacon")
def no_beacon(world: World) -> None:
    assert sup.state(world)["beacons"] == []
