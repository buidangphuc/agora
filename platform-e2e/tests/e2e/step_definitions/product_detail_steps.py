"""Steps for frontend/product_detail.feature (ui-phase-product-detail).

Variant listings are seeded through the gateway by the `@needsSeller` seller; the
server assigns the variant ids, which are read back so URL assertions can compare
`?variant=<id>`. UI assertions go through `ListingDetailPage`.
"""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.api.services import ListingService
from src.constants import PageName, timeouts
from src.models import Listing
from src.pages import ListingDetailPage
from src.utils import data as fake
from tests.e2e.support.world import World

_OUT_OF_STOCK_NAME = "512GB"


def _detail(world: World) -> ListingDetailPage:
    page: ListingDetailPage = world.get_page(PageName.LISTING_DETAIL)  # type: ignore[assignment]
    return page


def _listing_id(world: World) -> str:
    listing = world.state.listing
    assert listing and listing.listing_id, "No seeded listing in state"
    return listing.listing_id


# ── Seeding ──────────────────────────────────────────────────────────────
@given(
    parsers.parse(
        'a seeded listing with variants "{first}" at {first_price:d} and "{second}" at {second_price:d}'
    )
)
def seed_variant_listing(
    world: World, first: str, first_price: int, second: str, second_price: int
) -> None:
    seller = world.state.seeded_seller
    assert seller and seller.token, "No seeded seller in state (needs @needsSeller)"
    listing = Listing(
        title=f"[E2E][PDP] {fake.price_vnd():d}",
        price=first_price,
        stock=10,
        status="published",
        description="Sản phẩm có phân loại, seed tự động cho PDP E2E.",
    )
    svc = ListingService(token=seller.token)
    listing_id = svc.create_listing(
        listing,
        variants=[
            {"name": first, "sku": "SKU-A", "price": first_price, "stock": 10},
            {"name": second, "sku": "SKU-B", "price": second_price, "stock": 3},
            {"name": _OUT_OF_STOCK_NAME, "sku": "SKU-C", "price": second_price * 2, "stock": 0},
        ],
    )
    assert listing_id, "variant listing was not created"
    stored = svc.get_listing(listing_id)
    world.state.extra["variant_ids"] = {v["name"]: v["id"] for v in stored.get("variants", [])}
    world.state.listing = listing


# ── Navigation ───────────────────────────────────────────────────────────
@when("the buyer opens the variant listing")
def open_variant_listing(world: World) -> None:
    world.navigate_to(PageName.LISTING_DETAIL, listing_id=_listing_id(world))
    expect(_detail(world).add_to_cart_button).to_be_visible(timeout=timeouts.NAVIGATION)


@when(parsers.parse("the viewport is {width:d} pixels wide"))
def set_viewport_width(world: World, width: int) -> None:
    world.page.set_viewport_size({"width": width, "height": 812})


@when("the buyer scrolls to the reviews section")
def scroll_to_reviews(world: World) -> None:
    world.page.locator("#reviews").scroll_into_view_if_needed()


# ── Variant selection ────────────────────────────────────────────────────
# ── Purchase actions ─────────────────────────────────────────────────────
@when("the add-to-cart request is slowed down")
def slow_add_to_cart(world: World) -> None:
    def delay(route) -> None:  # noqa: ANN001
        # Server Actions are POSTs carrying the Next-Action header.
        if route.request.method == "POST" and route.request.headers.get("next-action"):
            world.page.wait_for_timeout(800)
        route.continue_()

    world.page.route("**/listing/**", delay)


@when(parsers.parse("the buyer increases the quantity {times:d} times"))
def increase_quantity(world: World, times: int) -> None:
    plus = _detail(world).quantity_increase
    for _ in range(times):
        if plus.is_enabled():
            plus.click()


@when("the buyer clicks Thêm vào giỏ")
def click_add_to_cart(world: World) -> None:
    _detail(world).add_to_cart_button.click()


@then("both purchase buttons are disabled and the clicked one is busy")
def buttons_busy(world: World) -> None:
    detail = _detail(world)
    expect(detail.add_to_cart_button).to_have_attribute("aria-busy", "true", timeout=timeouts.SHORT)
    expect(detail.add_to_cart_button).to_be_disabled()
    expect(detail.buy_now_button).to_be_disabled()


@then(parsers.parse('a toast "{text}" appears'))
def toast_appears(world: World, text: str) -> None:
    expect(_detail(world).toast(text)).to_be_visible(timeout=timeouts.DEFAULT)


@then("both purchase buttons are enabled again")
def buttons_enabled(world: World) -> None:
    detail = _detail(world)
    expect(detail.add_to_cart_button).to_be_enabled(timeout=timeouts.DEFAULT)
    expect(detail.buy_now_button).to_be_enabled(timeout=timeouts.DEFAULT)


@then(parsers.parse('the browser navigates to "{path}"'))
def browser_navigates_to(world: World, path: str) -> None:
    expect(world.page).to_have_url(
        re.compile(rf".*{re.escape(path)}(\?.*)?$"), timeout=timeouts.NAVIGATION
    )


# ── Mobile buy bar ───────────────────────────────────────────────────────
@then(parsers.parse('the buy bar is visible with the price "{text}"'))
def buy_bar_visible(world: World, text: str) -> None:
    bar = _detail(world).buy_bar
    expect(bar).to_be_visible(timeout=timeouts.DEFAULT)
    expect(bar).to_contain_text(text)


@then("no buy bar is visible")
def no_buy_bar(world: World) -> None:
    expect(_detail(world).buy_bar).to_be_hidden(timeout=timeouts.DEFAULT)


@then("exactly one Thêm vào giỏ button is visible")
def exactly_one_add_button(world: World) -> None:
    expect(_detail(world).add_to_cart_button).to_have_count(1, timeout=timeouts.DEFAULT)
    expect(_detail(world).add_to_cart_button).to_be_visible()


# ── Anchor nav and sections ──────────────────────────────────────────────
# ── Real data only ───────────────────────────────────────────────────────
# ── Not found ────────────────────────────────────────────────────────────
