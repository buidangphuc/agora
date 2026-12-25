"""AI magic-listing steps (client-side AI fill on the new-listing form)."""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.api.services import BaseService
from src.constants import PageName, timeouts
from src.constants import gateway_endpoints as ep
from src.models import Listing
from src.pages import SellerNewListingPage
from src.utils import data as fake
from tests.e2e.support import hrp_support as hrp
from tests.e2e.support import srm_support as srm
from tests.e2e.support.world import World

SIMILAR_PRICES = (100_000, 110_000, 120_000, 130_000, 140_000, 150_000)


@when("the seller opens the new listing form")
def open_new_listing_form(world: World) -> None:
    page: SellerNewListingPage = world.navigate_to(PageName.SELLER_NEW_LISTING)  # type: ignore[assignment]
    expect(page.title_input).to_be_visible(timeout=timeouts.DEFAULT)


@when("the seller clicks the AI generate button")
def click_ai_generate(world: World) -> None:
    # Magic Listing needs a typed title (it never invents one) and shows a
    # suggestion card; the form changes only when the seller applies it.
    page: SellerNewListingPage = world.get_page(PageName.SELLER_NEW_LISTING)  # type: ignore[assignment]
    page.wait_until_interactive(page.title_input)
    page.title_input.fill("Laptop Dell XPS 13 9340 Chính Hãng")
    expect(page.magic_generate).to_be_enabled(timeout=timeouts.DEFAULT)
    page.magic_generate.click()
    expect(page.magic_suggestion).to_be_visible(timeout=timeouts.LONG)


@then("the description field is filled by AI")
def description_filled(world: World) -> None:
    description = world.page.locator("#description")
    expect(description).not_to_have_value("", timeout=timeouts.DEFAULT)


def _suggest_for(world: World, title: str) -> SellerNewListingPage:
    page: SellerNewListingPage = world.get_page(PageName.SELLER_NEW_LISTING)  # type: ignore[assignment]
    page.wait_until_interactive(page.title_input)
    page.title_input.fill(title)
    expect(page.magic_generate).to_be_enabled(timeout=timeouts.DEFAULT)
    page.magic_generate.click()
    expect(page.magic_suggestion).to_be_visible(timeout=timeouts.LONG)
    return page


def _found(client: BaseService, query: str) -> set[str]:
    hits = client.post(ep.SEARCH_LISTINGS, {"query": query}).get("hits") or []
    return {hit.get("listingId", "") for hit in hits}


@given("three other sellers have two similar listings each")
def similar_listings(world: World) -> None:
    title = f"{hrp.word()} {hrp.word()}"
    sf = world.service_factory
    ids: set[str] = set()
    for first, second in zip(SIMILAR_PRICES[:3], SIMILAR_PRICES[3:], strict=True):
        sf.set_token(
            sf.auth.register(fake.unique_username(), world.settings.seed_password, "seller")
        )
        for price in (first, second):
            ids.add(
                sf.listing.create_listing(
                    Listing(title=title, price=price, stock=5, description="E2E")
                )
            )
    client = BaseService(token=None)
    try:
        srm.eventually(
            lambda: ids <= _found(client, title),
            "the six similar listings to be searchable",
            90.0,
        )
    finally:
        client.close()
    world.state.extra["similar_title"] = title


@when("the seller asks AI for a suggestion for the same product")
def suggest_same_product(world: World) -> None:
    _suggest_for(world, world.state.extra["similar_title"])


@when("the seller asks AI for a suggestion for a product nobody sells")
def suggest_unknown_product(world: World) -> None:
    _suggest_for(world, f"{hrp.word()} {hrp.word()}")


@then(
    parsers.parse(
        "the suggested price lies inside their prices and names {count:d} similar products"
    )
)
def price_from_similar_listings(world: World, count: int) -> None:
    page: SellerNewListingPage = world.get_page(PageName.SELLER_NEW_LISTING)  # type: ignore[assignment]
    expect(page.magic_suggestion).to_contain_text(f"Dựa trên {count} sản phẩm tương tự")
    text = page.magic_price_range.inner_text()
    low, high = (int(re.sub(r"\D", "", part)) for part in text.split(" - "))
    assert SIMILAR_PRICES[0] <= low <= high <= SIMILAR_PRICES[-1], text


@then("the form says that there are too few similar products")
def no_price_suggested(world: World) -> None:
    page: SellerNewListingPage = world.get_page(PageName.SELLER_NEW_LISTING)  # type: ignore[assignment]
    expect(page.magic_suggestion).to_contain_text("Chưa đủ sản phẩm tương tự để gợi ý giá")
    expect(page.magic_price_range).to_have_count(0)
