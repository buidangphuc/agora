"""Step definitions for promotion e2e: qualifying cart, voucher totals and the flash-sale listing.

Self-contained: every precondition (seller, listing, buyer, address, cart, and the
flash-sale campaign) is seeded through the gateway API by the same principal that the
browser is then logged in as, so the checkout server component renders the seeded
cart/address. Mirrors the seeding + api-login pattern used by buyer/order steps.
"""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, then

from config.settings import get_settings
from src.constants import PageName, timeouts
from src.models import Listing, User
from src.pages import CheckoutPage
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.support.world import World

SETTINGS = get_settings()

# Platform voucher already present in the promotion DB: 10% off, no min-spend.
_SAVE10_PERCENT = 10
_QUALIFYING_SUBTOTAL = 1_000_000  # >= 500k -> free shipping, so total = subtotal - discount


def _vnd(text: str) -> int:
    """Parse the VND amount from a summary line, e.g. 'Mã giảm giá (SAVE10):\\n- 100.000 VND'
    -> 100000. Reads the number immediately before 'VND' so labels like '(SAVE10)'
    never leak into the amount; falls back to all digits when no 'VND' suffix exists."""
    m = re.search(r"([\d.]+)\s*VND", text or "")
    cleaned = re.sub(r"[^\d]", "", m.group(1) if m else (text or ""))
    return int(cleaned) if cleaned else -1


def _seed_seller_listing(world: World, price: int) -> Listing:
    sf = world.service_factory
    seller_name = fake.unique_username("promo_seller")
    seller_token = sf.auth.register(seller_name, SETTINGS.seed_password, "seller")
    sf.set_token(seller_token)
    listing = Listing(
        title=f"[E2E][Promo] {fake.price_vnd():d}",
        category_id="cat-electronics",
        price=price,
        stock=100,
        status="published",
        description="Sản phẩm seed tự động cho Promotion E2E.",
    )
    sf.listing.create_listing(listing)
    world.state.seeded_seller = User(
        username=seller_name, password=SETTINGS.seed_password, role="seller", token=seller_token
    )
    world.state.listing = listing
    world.logger.info(f"Seeded promo listing {listing.listing_id} @ {price}")
    return listing


# ── Voucher redemption at checkout ───────────────────────────────────────
@given("a promotion buyer has a qualifying cart and a saved address")
def promo_buyer_qualifying_cart(world: World) -> None:
    listing = _seed_seller_listing(world, _QUALIFYING_SUBTOTAL)

    sf = world.service_factory
    buyer_name = fake.unique_username("promo_buyer")
    buyer_token = sf.auth.register(buyer_name, SETTINGS.seed_password, "buyer")
    sf.set_token(buyer_token)
    sf.address.create_address(
        recipient_name="Nguyen Van A",
        phone="0912345678",
        street="29 Lieu Giai",
        city="Ha Noi",
        ward="Phuong Lieu Giai",
        district="Quan Ba Dinh",
        is_default=True,
    )
    sf.cart.add_to_cart(listing_id=listing.listing_id, quantity=1)

    buyer = User(
        username=buyer_name, password=SETTINGS.seed_password, role="buyer", token=buyer_token
    )
    login_via_api(world, buyer)  # injects the session cookie for the browser
    world.state.extra["subtotal"] = _QUALIFYING_SUBTOTAL
    world.logger.info(f"Promo buyer {buyer_name} has cart subtotal {_QUALIFYING_SUBTOTAL}")


@then("the voucher discount is shown and the order total is reduced")
def voucher_discount_shown(world: World) -> None:
    checkout: CheckoutPage = world.get_page(PageName.CHECKOUT)  # type: ignore[assignment]
    subtotal = world.state.extra["subtotal"]
    expected_discount = subtotal * _SAVE10_PERCENT // 100

    # The discount row is always rendered ("-" until the server preview lands), so wait
    # for an amount rather than for the row.
    expect(checkout.voucher_discount).to_have_text(re.compile(r"\d"), timeout=timeouts.DEFAULT)
    assert (
        _vnd(checkout.voucher_discount.inner_text()) == expected_discount
    ), f"discount line != {expected_discount}: {checkout.voucher_discount.inner_text()!r}"

    total = _vnd(checkout.order_total.inner_text())
    # Subtotal >= 500k => free shipping, so total = subtotal - discount.
    assert (
        total == subtotal - expected_discount
    ), f"order total {total} != {subtotal - expected_discount}"
    assert total < subtotal, "order total was not reduced by the voucher"
    world.logger.info(f"Discount {expected_discount} applied; total {total} (< {subtotal})")
