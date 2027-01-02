"""Binds search/variant_option_filters.feature."""

from __future__ import annotations

import random
import re
import string
import time
import uuid

from playwright.sync_api import expect
from pytest_bdd import given, parsers, scenarios, then, when

from config.settings import get_settings
from src.api.services import BaseService, variant_options
from src.constants import PageName, timeouts
from src.constants import gateway_endpoints as ep
from src.models import Listing
from src.pages import SearchPage
from src.utils import data as fake
from tests.e2e.support.world import World

SETTINGS = get_settings()
INDEX_WAIT_SECONDS = 60

scenarios("search/variant_option_filters.feature")


def _search(world: World) -> SearchPage:
    return world.get_page(PageName.SEARCH)  # type: ignore[return-value]


def _wait_until_indexed(keyword: str, listing_ids: set[str]) -> None:
    client = BaseService(token=None)
    deadline = time.monotonic() + INDEX_WAIT_SECONDS
    found: set[str] = set()
    try:
        while time.monotonic() < deadline:
            hits = client.post(ep.SEARCH_LISTINGS, {"query": keyword}).get("hits") or []
            found = {h.get("listingId", "") for h in hits}
            if listing_ids <= found:
                return
            time.sleep(1)
    finally:
        client.close()
    raise AssertionError(f"{listing_ids - found} not indexed in {INDEX_WAIT_SECONDS} s")


@given(
    parsers.parse(
        'a shirt with a pink variant and a lamp titled "{lamp_title}" are indexed under one keyword'
    )
)
def shirt_and_lamp(world: World, lamp_title: str) -> None:
    keyword = "opt" + "".join(random.choices(string.ascii_lowercase, k=10))
    sf = world.service_factory
    sf.set_token(
        sf.auth.register(fake.unique_username("options"), SETTINGS.seed_password, "seller")
    )

    def create(title: str, category_id: str, options: list[dict[str, str]]) -> str:
        return sf.listing.create_listing(
            Listing(
                title=f"{title} {keyword}",
                category_id=category_id,
                price=250_000,
                stock=10,
                status="published",
                description="E2E",
            ),
            variants=[
                {
                    "options": options,
                    "sku": f"E2E-{uuid.uuid4().hex[:8]}",
                    "price": 250_000,
                    "stock": 10,
                }
            ],
        )

    shirt = create("Áo thun", "cat-fashion", variant_options(color="hong", size="l"))
    lamp = create(lamp_title, "cat-home", variant_options(other_color="Đen trắng"))
    _wait_until_indexed(keyword, {shirt, lamp})
    world.state.extra["options"] = {"keyword": keyword, "shirt": shirt, "lamp": lamp}


@when("the buyer opens the search results for that keyword")
def opens_results(world: World) -> None:
    search = _search(world)
    search.open_query(world.state.extra["options"]["keyword"])
    search.wait_for_result_count(2, timeout=timeouts.NAVIGATION)


@then(parsers.parse('the colour filter offers "{label}" and neither black nor white'))
def offers_colour(world: World, label: str) -> None:
    colours = _search(world).facets_sidebar.get_by_test_id("facet-sku-color")
    expect(colours.get_by_text(label, exact=True)).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(colours.get_by_test_id("facet-bucket")).to_have_count(1)


@when(parsers.parse('the buyer picks the colour "{label}"'))
def picks_colour(world: World, label: str) -> None:
    colours = _search(world).facets_sidebar.get_by_test_id("facet-sku-color")
    colours.get_by_text(label, exact=True).click()


@then("only the shirt is listed and the lamp is not")
def only_the_shirt(world: World) -> None:
    search = _search(world)
    seeded = world.state.extra["options"]
    expect(world.page).to_have_url(re.compile(r"sku\.color=hong"), timeout=timeouts.NAVIGATION)
    search.wait_for_result_count(1, timeout=timeouts.NAVIGATION)
    expect(
        search.results_wrapper.locator(f'a[href^="/listing/{seeded["shirt"]}"]').first
    ).to_be_visible()
    expect(search.results_wrapper.locator(f'a[href^="/listing/{seeded["lamp"]}"]')).to_have_count(0)
