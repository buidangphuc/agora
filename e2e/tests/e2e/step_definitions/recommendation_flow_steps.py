"""Shared recommendation steps: real people and listings, one request or page, one outcome."""

from __future__ import annotations

import re
import time

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.api.services.recommendation_service import CONTEXT_HOMEPAGE, CONTEXT_SIMILAR_ITEMS
from src.constants import PageName, timeouts
from src.core.base_page import goto_streamed
from src.pages.components import RecommendationsRowComponent
from tests.e2e.flows import recommendation_flow as flow
from tests.e2e.support.world import World

_ROW_WAIT_S = 30.0


def recommendations_row(world: World) -> RecommendationsRowComponent:
    """The recommendations row of the open page: home, or a product page."""
    name = PageName.LISTING_DETAIL if "/listing/" in world.page.url else PageName.HOME
    return world.get_page(name).recommendations  # type: ignore[attr-defined]


def _posted(world: World) -> list:
    if "recs_listings" not in world.state.extra:
        world.state.extra["recs_listings"] = flow.post_listings()
    return world.state.extra["recs_listings"]


def _ask(world: World, context: str = CONTEXT_HOMEPAGE, seed_listing_id: str = ""):  # noqa: ANN202
    resp = flow.ask(world.service_factory.recommendation, context, seed_listing_id=seed_listing_id)
    world.state.extra["recs_response"] = resp
    return resp


def row_shown(world: World) -> bool:
    """Whether the open page shows the row; it must when the answer names a listing to show."""
    row = recommendations_row(world)
    expect(world.page.locator("section[aria-busy='true']")).to_have_count(0, timeout=timeouts.LONG)
    if row.section.count():
        return True
    seed = world.page.url.rsplit("/listing/", 1)[-1] if "/listing/" in world.page.url else ""
    resp = _ask(world, CONTEXT_SIMILAR_ITEMS if seed else CONTEXT_HOMEPAGE, seed)
    flow.assert_handled(resp)
    deadline = time.monotonic() + _ROW_WAIT_S
    while flow.has_live_listing(resp) and time.monotonic() < deadline:
        goto_streamed(world.page, world.page.url)
        if row.section.count():
            return True
    assert not flow.has_live_listing(resp), "recommendations were answered but the row is missing"
    expect(row.heading).to_have_count(0)
    return False


@given("a seller has posted listings")
def seller_posted_listings(world: World) -> None:
    _posted(world)


@when("the buyer opens one of those listings")
def buyer_opens_listing(world: World) -> None:
    world.navigate_to(PageName.LISTING_DETAIL, listing_id=_posted(world)[0].listing_id)
    detail = world.get_page(PageName.LISTING_DETAIL)
    expect(detail.add_to_cart_button).to_be_visible(  # type: ignore[attr-defined]
        timeout=timeouts.NAVIGATION
    )


@when("the buyer adds one of those listings to the cart")
def buyer_adds_listing(world: World) -> None:
    world.service_factory.cart.add_to_cart(listing_id=_posted(world)[0].listing_id, quantity=1)


@when("the buyer asks for home-feed recommendations through the gateway")
def buyer_asks_home_feed(world: World) -> None:
    _ask(world)


@then("the gateway answers with recommendations, or reports unavailable while no model is trained")
def answer_is_handled(world: World) -> None:
    flow.assert_handled(world.state.extra["recs_response"])


@then("the recommendations row shows cards, or the page has no row when there is nothing to show")
def row_or_no_row(world: World) -> None:
    shown = row_shown(world)
    world.state.extra["recs_row"] = shown
    if shown:
        expect(recommendations_row(world).cards.first).to_be_visible(timeout=timeouts.LONG)


@then("a recommended card opens its listing page")
def card_opens_listing(world: World) -> None:
    if not world.state.extra["recs_row"]:
        return
    recommendations_row(world).cards.first.click()
    world.page.wait_for_url(re.compile(r".*/listing/"), timeout=timeouts.NAVIGATION)
    detail = world.get_page(PageName.LISTING_DETAIL)
    expect(detail.title).to_be_visible(timeout=timeouts.NAVIGATION)  # type: ignore[attr-defined]
