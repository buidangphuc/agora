"""Steps of frontend/advertised_price_ui.feature (change frontend-advertised-price).

Black box: the browser drives the PDP and the checkout wizard; accounts, listings, flash
campaigns and carts are seeded through the gateway, and the expected figures are read from the
real CalculateShippingFee and ListBuyerOrders, never recomputed from a copy of the rule.
"""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from tests.e2e.flows.kyc_flow import admin_token
from tests.e2e.flows.oic_inv_flow import poll
from tests.e2e.step_definitions.d2_checkout_steps import summary_rows
from tests.e2e.support import advertised_price_ui_support as sup
from tests.e2e.support import d2_support as d2
from tests.e2e.support import flash_support as fs
from tests.e2e.support import shipping_support as ship
from tests.e2e.support.world import World

ALL_CITIES = ("Hà Nội", "Đà Nẵng", "Cần Thơ", "Hồ Chí Minh")
SHOP_PROVINCE = "Hà Nội"
SENDING = f"Gửi từ {SHOP_PROVINCE}"


# ── Given ────────────────────────────────────────────────────────────────
@given(parsers.parse("an advertised-price listing priced {price:d}"))
def listing(world: World, price: int) -> None:
    shop = d2.seed_shop(price=price)
    ship.wait_ship_from(shop["listing_id"], SHOP_PROVINCE)
    sup.state(world)["shop"] = shop


@given(parsers.parse('an advertised-price buyer "{label}" with the default address city "{city}"'))
def named_buyer(world: World, label: str, city: str) -> None:
    sup.state(world)["buyers"][label] = sup.register_buyer(city)


@given(
    parsers.parse(
        'an advertised-price buyer in "{city}" has a cart with one flash-priced item '
        "regular {regular:d} and sale {sale:d}"
    )
)
def buyer_with_flash_cart(world: World, city: str, regular: int, sale: int) -> None:
    st = sup.state(world)
    # The campaign exists before the add, so the cart line is priced at the sale price.
    d2.seed_buyer(world, address_city=city)
    shop = d2.seed_shop(price=regular)
    ship.wait_ship_from(shop["listing_id"], SHOP_PROVINCE)
    st["campaign"] = fs.create_campaign(shop["token"], shop["listing_id"], sale, 10)
    d2.add_to_cart(world, shop)
    st.update(shop=shop, city=city, regular=regular, sale=sale)
    st["buyer_token"] = world.state.extra["d2_buyer"].token
    lines = d2.buyer_cart(world).get_cart().get("cart", {}).get("items", [])
    assert [int(line.get("unitPrice", 0)) for line in lines] == [
        sale
    ], f"the cart line is not at the flash price: {lines}"


# ── When ─────────────────────────────────────────────────────────────────
def _open_listing(world: World) -> None:
    shop = sup.state(world)["shop"]
    world.page.goto(
        f"{world.settings.base_url}/listing/{shop['listing_id']}", wait_until="domcontentloaded"
    )


@when(parsers.parse('"{label}" opens the advertised-price listing page'))
def buyer_opens_pdp(world: World, label: str) -> None:
    buyer = sup.state(world)["buyers"][label]
    sup.sign_in_browser(world, buyer["token"])
    _open_listing(world)


@when("an anonymous visitor opens the advertised-price listing page")
def anonymous_opens_pdp(world: World) -> None:
    sup.sign_in_browser(world, None)
    _open_listing(world)


@when("the flash campaign of the cart item is switched off")
def campaign_off(world: World) -> None:
    fs.cancel_campaign(admin_token(), sup.state(world)["campaign"])


# ── Then: PDP ────────────────────────────────────────────────────────────
def _row_text(world: World) -> str:
    row = sup.shipping_row(world.page)
    expect(row).to_contain_text("500.000", timeout=timeouts.DEFAULT)
    return row.inner_text()


def _destination_text(world: World) -> str:
    """The row without the sending province of the shop, which every visitor sees."""
    expect(sup.shipping_row(world.page)).to_contain_text(SENDING, timeout=timeouts.DEFAULT)
    return " ".join(_row_text(world).split()).replace(SENDING, "")


@then(parsers.parse('the shipping row names the city "{city}" and not the city "{other}"'))
def row_names_own_city(world: World, city: str, other: str) -> None:
    expect(sup.shipping_row(world.page)).to_contain_text(f"đến {city}", timeout=timeouts.DEFAULT)
    text = _destination_text(world)
    assert other not in text, f"another buyer's city leaked into the row: {text}"


@then("the shipping row names no city")
def row_names_no_city(world: World) -> None:
    text = _destination_text(world)
    for city in ALL_CITIES:
        assert city not in text, f"anonymous row names {city}: {text}"


# ── Then: checkout ───────────────────────────────────────────────────────
def _orders(world: World) -> list[dict]:
    return sup.buyer_orders(sup.state(world)["buyer_token"])


@then("the buyer has no orders")
def no_orders(world: World) -> None:
    orders = _orders(world)
    assert not orders, f"the refused checkout left orders: {orders}"


@then(
    parsers.re(
        r"the buyer ends up with exactly one order whose total_amount is (?P<total>\d+|the shown total)"
    )
)
def one_order_total(world: World, total: str) -> None:
    st = sup.state(world)
    expected = st["shown_total"] if total == "the shown total" else int(total)
    got = poll(lambda: len(_orders(world)) == 1, timeout_s=20)
    orders = _orders(world)
    assert got, f"expected exactly one order, got {orders}"
    assert int(orders[0].get("totalAmount", 0)) == expected, orders[0]


@then("the checkout alert shows the price-changed message")
def price_changed_alert(world: World) -> None:
    alert = world.page.get_by_role("alert").filter(has_text=sup.PRICE_CHANGED_MESSAGE)
    expect(alert.first).to_be_visible(timeout=timeouts.NAVIGATION)


@then(parsers.parse("the summary total is the subtotal {subtotal:d} plus the server shipping fee"))
def total_is_subtotal_plus_fee(world: World, subtotal: int) -> None:
    st = sup.state(world)
    expected = sup.total_with_shipping(
        st["buyer_token"], st["city"], subtotal, st["shop"]["listing_id"]
    )
    # the page refreshed after the refusal: wait for the re-priced summary
    ok = poll(lambda: summary_rows(world.page).get("total") == expected, timeout_s=15)
    rows = summary_rows(world.page)
    assert ok, f"summary {rows}, expected subtotal {subtotal} and total {expected}"
    assert rows["subtotal"] == subtotal, rows
    st["shown_total"] = rows["total"]
