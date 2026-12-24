"""Steps for buyer/cart_checkout.feature (ui-phase-cart-checkout).

Reuse-first: login, "opens the cart", "proceeds to checkout", the promo seeding step
("a promotion buyer has a qualifying cart and a saved address") and the shop-name
seeding steps come from their own modules; only the new cart/checkout UI
behaviour is defined here. Preconditions are seeded through the gateway API by the
same principal the browser is logged in as.
"""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import PageName, timeouts
from src.pages import CartPage, CheckoutPage
from src.utils import data as fake
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.support.world import World

SETTINGS = get_settings()
_MOBILE = {"width": 375, "height": 812}


def _cart(world: World) -> CartPage:
    return world.get_page(PageName.CART)  # type: ignore[return-value]


def _checkout(world: World) -> CheckoutPage:
    return world.get_page(PageName.CHECKOUT)  # type: ignore[return-value]


# ── Cart: shop groups ────────────────────────────────────────────────────
@when("the buyer opens the cart with the seeded session")
def buyer_opens_cart_with_session(world: World) -> None:
    """The shop-name seeding step logs the buyer in through the API only; set the browser cookie."""
    token = world.state.extra["buyer_token"]
    world.context.add_cookies(session_cookies(world.settings, token))
    world.navigate_to(PageName.CART)


@then(parsers.parse('the cart shows two shop groups headed "{first}" and "{second}"'))
def cart_two_shop_groups(world: World, first: str, second: str) -> None:
    cart = _cart(world)
    expect(cart.shop_groups).to_have_count(2, timeout=timeouts.DEFAULT)
    expect(cart.shop_header(first)).to_be_visible()
    expect(cart.shop_header(second)).to_be_visible()
    # a real name is shown, never the id fallback
    expect(cart.shop_groups.get_by_text("Shop #", exact=False)).to_have_count(0)


# ── Checkout wizard ──────────────────────────────────────────────────────
@when("the buyer opens the checkout page")
def buyer_opens_checkout(world: World) -> None:
    world.navigate_to(PageName.CHECKOUT)
    expect(_checkout(world).stepper).to_be_visible(timeout=timeouts.NAVIGATION)


@when(parsers.parse('the buyer goes to the "{step}" checkout step'))
def buyer_goes_to_step(world: World, step: str) -> None:
    _checkout(world).continue_to(step)


# ── Placing an order: saga failure ───────────────────────────────────────


@given("another buyer exhausts the listing stock")
def another_buyer_exhausts_stock(world: World) -> None:
    sf = world.service_factory
    listing = world.state.listing
    stock = listing.stock if listing and listing.stock else 100
    buyer_token = sf._token if hasattr(sf, "_token") else None  # noqa: SLF001 - restore below
    other = fake.unique_username("promo_other_buyer")
    token = sf.auth.register(other, SETTINGS.seed_password, "buyer")
    sf.set_token(token)
    sf.address.create_address(
        recipient_name="Le Van C",
        phone="0911111111",
        street="1 Tran Phu",
        city="Ha Noi",
        is_default=True,
    )
    sf.cart.add_to_cart(listing_id=listing.listing_id, quantity=stock)
    sf.order.create_order({"paymentMethod": "PAYMENT_METHOD_COD"})
    if buyer_token:
        sf.set_token(buyer_token)


def _document_top(locator) -> float:  # noqa: ANN001
    """Top of the element in document coordinates: clicking scrolls the page, which changes
    its viewport-relative `bounding_box` without the layout having shifted."""
    return locator.evaluate("el => el.getBoundingClientRect().top + window.scrollY")


@when("the buyer places the order in the browser")
def buyer_places_order_in_browser(world: World) -> None:
    checkout = _checkout(world)
    expect(checkout.place_order_button).to_be_enabled(timeout=timeouts.DEFAULT)
    world.state.extra["cta_top"] = _document_top(checkout.place_order_button)
    checkout.place_order_button.click()


@then("an error alert is shown")
def saga_alert_shown(world: World) -> None:
    expect(_checkout(world).saga_alert).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the place order button did not move")
def cta_unmoved(world: World) -> None:
    before = world.state.extra["cta_top"]
    after = _document_top(_checkout(world).place_order_button)
    assert abs(before - after) < 1, f"place order button moved from {before} to {after}"


# ── Mobile layout ────────────────────────────────────────────────────────
@when("the buyer opens the cart at 375px width")
def buyer_opens_cart_mobile(world: World) -> None:
    world.page.set_viewport_size(_MOBILE)
    world.navigate_to(PageName.CART)
    expect(_cart(world).shop_groups.first).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the cart has no horizontal overflow and the quantity control and buy button are visible")
def cart_mobile_ok(world: World) -> None:
    cart = _cart(world)
    assert cart.horizontal_overflow() <= 0, "cart overflows horizontally at 375px"
    expect(cart.increase_quantity_button).to_be_visible()
    expect(cart.buy_button).to_be_visible()
