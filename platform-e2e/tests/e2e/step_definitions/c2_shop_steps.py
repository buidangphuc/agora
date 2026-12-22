"""Extra shop-display-name steps (area c2): validation, spoofing, batch edge cases, UI lists.

Builds on shop_display_name_steps (seeding a named seller, second seller, cart).
"""

from __future__ import annotations

import re
import time
import uuid

import httpx
from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.api.services import ListingService
from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.models import Listing
from tests.e2e.flows import stop_container
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
from tests.e2e.support import oic_order_support as oic
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support.world import World

SETTINGS = get_settings()


def _seller_id(world: World) -> str:
    seller = world.state.seeded_seller
    assert seller and seller.token, "No seeded seller in state (needs @needsSeller)"
    return _principal_id(seller.token)


def _seller_token(world: World) -> str:
    return world.state.seeded_seller.token


def _assert_invalid(resp: httpx.Response) -> None:
    assert resp.status_code == httpx.codes.BAD_REQUEST, f"{resp.status_code}: {resp.text}"
    assert resp.json().get("code") == "invalid_argument", resp.text


# ── Invalid names ────────────────────────────────────────────────────────
# ── Spoofed seller id ────────────────────────────────────────────────────
# ── Batch edge cases ─────────────────────────────────────────────────────
# ── Following list ───────────────────────────────────────────────────────
@when("the buyer opens the following page")
def open_following(world: World) -> None:
    world.page.goto(f"{world.settings.base_url}/account/following", wait_until="domcontentloaded")


# ── Product detail ───────────────────────────────────────────────────────
@given("the seller has a published listing")
def seller_has_listing(world: World) -> None:
    listing = Listing(
        title=f"[E2E] Shop header listing {uuid.uuid4().hex[:6]}",
        category_id="cat-electronics",
        price=1_000_000,
        stock=5,
        status="published",
        description="Seed for the PDP shop header e2e.",
    )
    ListingService(token=_seller_token(world)).create_listing(listing)
    world.state.extra["pdp_listing_id"] = listing.listing_id


@when("a visitor opens that listing")
def visitor_opens_listing(world: World) -> None:
    goto_streamed(
        world.page,
        f"{world.settings.base_url}/listing/{world.state.extra['pdp_listing_id']}",
    )


@then(parsers.parse('the product page shop header shows "{name}" and links to the seller\'s shop'))
def pdp_shop_header(world: World, name: str) -> None:
    card = world.page.get_by_test_id("shop-header-card")
    expect(card).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(card.get_by_test_id("shop-name")).to_have_text(name, timeout=timeouts.DEFAULT)
    link = card.get_by_role("link", name=re.compile("Xem Shop"))
    expect(link).to_have_attribute("href", f"/shop/{_seller_id(world)}")


# ── Lookup failure (destructive) ─────────────────────────────────────────
@when("team-domain is stopped so the batch lookup fails")
def stop_domain(world: World) -> None:
    name = oic.domain_container()
    restore = stop_container(name)

    def _restore() -> None:
        restore()
        pe.wait_healthy(name)
        deadline = time.monotonic() + 60
        while time.monotonic() < deadline:
            try:
                if ListingService().get_storefront(_seller_id(world)) is not None:
                    return
            except Exception:  # noqa: BLE001 - still coming back up
                time.sleep(1)

    world.add_cleanup(_restore)


@then('the cart still renders both items with the "Shop #" fallback header of each seller')
def cart_fallback_headers(world: World) -> None:
    page = world.page
    for seller_id in world.state.extra["cart_seller_ids"]:
        header = page.get_by_test_id("cart-shop-group").get_by_role(
            "link", name=f"Shop #{seller_id[:6]}", exact=True
        )
        expect(header).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.get_by_test_id("cart-shop-group")).to_have_count(2)
