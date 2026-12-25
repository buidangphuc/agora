"""Binds search/search_without_accents.feature."""

from __future__ import annotations

import random
import string
import time

from playwright.sync_api import expect
from pytest_bdd import given, scenarios, then, when

from config.settings import get_settings
from src.api.services import BaseService
from src.constants import PageName, timeouts
from src.constants import gateway_endpoints as ep
from src.models import Listing
from src.pages import HomePage, SearchPage
from src.utils import data as fake
from tests.e2e.support.world import World

SETTINGS = get_settings()
INDEX_WAIT_SECONDS = 60

scenarios("search/search_without_accents.feature")


def _home(world: World) -> HomePage:
    return world.get_page(PageName.HOME)  # type: ignore[return-value]


def _wait_until_indexed(title: str, listing_id: str) -> None:
    client = BaseService(token=None)
    deadline = time.monotonic() + INDEX_WAIT_SECONDS
    try:
        while time.monotonic() < deadline:
            hits = client.post(ep.SEARCH_LISTINGS, {"query": title}).get("hits") or []
            if any(h.get("listingId") == listing_id for h in hits):
                return
            time.sleep(1)
    finally:
        client.close()
    raise AssertionError(f"listing {listing_id} was not indexed in {INDEX_WAIT_SECONDS} s")


@given("a published listing whose title has Vietnamese accents is indexed")
def accented_listing(world: World) -> None:
    unique = "".join(random.choices(string.ascii_lowercase, k=10))
    title = f"Điện{unique} đỏ{unique}"
    sf = world.service_factory
    sf.set_token(sf.auth.register(fake.unique_username("accent"), SETTINGS.seed_password, "seller"))
    listing_id = sf.listing.create_listing(
        Listing(title=title, price=250_000, stock=10, status="published", description="E2E")
    )
    _wait_until_indexed(title, listing_id)
    world.state.extra["accents"] = {
        "title": title,
        "typed": f"dien{unique} do{unique}",
        "listing_id": listing_id,
    }


@when("the buyer types that title without accents in the search bar")
def types_without_accents(world: World) -> None:
    home = _home(world)
    home.navigate()
    home.wait_until_interactive(home.header.search_input)
    home.header.search_input.press_sequentially(world.state.extra["accents"]["typed"])


@then("the search bar suggests the accented title")
def suggests_title(world: World) -> None:
    option = _home(world).header.search_suggestion(world.state.extra["accents"]["title"])
    expect(option).to_be_visible(timeout=timeouts.NAVIGATION)


@when("the buyer submits the search")
def submits_search(world: World) -> None:
    _home(world).header.search_input.press("Enter")


@then("the search page shows that listing")
def shows_listing(world: World) -> None:
    search: SearchPage = world.get_page(PageName.SEARCH)  # type: ignore[assignment]
    card = search.results_wrapper.locator(
        f'a[href^="/listing/{world.state.extra["accents"]["listing_id"]}"]'
    )
    expect(card.first).to_be_visible(timeout=timeouts.NAVIGATION)
