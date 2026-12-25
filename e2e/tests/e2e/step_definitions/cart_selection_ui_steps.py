"""Steps for frontend/cart_selection_ui.feature (change frontend-cart-selection).

Black box: shops, listings, buyers and carts are seeded through the gateway; line ids come from
the buyer's own `GetCart`, placed orders and the remaining cart are read back from the gateway.
The selection checkboxes are located by role inside each shop group (first checkbox of a group =
the shop's select-all, the following ones = its lines in cart order).
"""

from __future__ import annotations

import re
from typing import Any
from urllib.parse import urlencode

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import PageName, timeouts
from src.pages import CheckoutPage
from tests.e2e.support import cart_selection_support as cs
from tests.e2e.support import checkout_coherence_support as cc
from tests.e2e.support.world import World

SHOP_LAYOUT = [["A1", "A2"], ["B1"]]
ORDER_DONE = re.compile(r".*/(account/orders|checkout/pay).*")


def keys(text: str) -> list[str]:
    return [k.strip() for k in text.split(",") if k.strip()]


def base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


def checkout_page(world: World) -> CheckoutPage:
    return world.get_page(PageName.CHECKOUT)  # type: ignore[return-value]


def items_href(ids: list[str]) -> str:
    return "/checkout?" + urlencode({"items": ",".join(ids)})


def token(world: World) -> str:
    return cs.ctx(world)["buyer"].token


def group_checkboxes(world: World, group: int):  # noqa: ANN201
    groups = world.page.get_by_test_id("cart-shop-group")
    return groups.nth(group).get_by_role("checkbox")


def place_from_checkout(world: World) -> None:
    page = checkout_page(world)
    expect(page.stepper).to_be_visible(timeout=timeouts.NAVIGATION)
    page.continue_to("confirm")
    button = page.place_order_button
    expect(button).to_be_enabled(timeout=timeouts.DEFAULT)
    world.page.wait_for_timeout(500)
    button.click()
    world.page.wait_for_url(ORDER_DONE, timeout=timeouts.NAVIGATION, wait_until="commit")


# ── Given ────────────────────────────────────────────────────────────────
@given("a cs buyer has 3 cart lines, two from shop A and one from shop B")
def three_lines(world: World) -> None:
    c = cs.seed_three_lines(world)
    c["listings"] = {
        "A1": c["shop_a"]["listing_id"],
        "A2": c["a2"]["listing_id"],
        "B1": c["shop_b"]["listing_id"],
    }


# ── When ─────────────────────────────────────────────────────────────────
@when("the cs buyer opens the cart")
def open_cart(world: World) -> None:
    world.page.goto(f"{base(world)}/cart", wait_until="domcontentloaded")
    world.page.wait_for_load_state("networkidle")
    world.page.wait_for_timeout(500)


@when(parsers.parse('the cs buyer ticks only the line "{key}"'))
def tick_only(world: World, key: str) -> None:
    for g, lines in enumerate(SHOP_LAYOUT):
        boxes = group_checkboxes(world, g)
        expect(boxes).to_have_count(1 + len(lines), timeout=timeouts.DEFAULT)
        for j, line in enumerate(lines):
            box = boxes.nth(1 + j)
            if line == key:
                expect(box).to_be_checked()
            else:
                box.uncheck()
                expect(box).not_to_be_checked()


@when("the cs buyer follows the buy action and places the order")
def follow_buy(world: World) -> None:
    link = world.page.locator('a[href^="/checkout"]:visible').first
    expect(link).to_be_visible(timeout=timeouts.DEFAULT)
    link.click()
    world.page.wait_for_url(re.compile(r".*/checkout\?"), timeout=timeouts.NAVIGATION)
    place_from_checkout(world)


# ── Then: cart page ──────────────────────────────────────────────────────
@then(parsers.parse('the cs buy action links to the checkout of the lines "{lines}"'))
def buy_links(world: World, lines: str) -> None:
    ids = cs.ctx(world)["ids"]
    want = items_href([ids[k] for k in keys(lines)])
    link = world.page.locator('a[href^="/checkout"]:visible').first
    expect(link).to_have_attribute("href", want, timeout=timeouts.DEFAULT)


# ── Then: orders and cart ────────────────────────────────────────────────
def placed_items(world: World, count: int) -> list[dict[str, Any]]:
    orders = cs.wait_orders(token(world), count)
    return [cc.get_order(token(world), o["id"]) for o in orders]


@then(parsers.parse('the cs buyer has exactly 1 order and it holds only the line "{key}"'))
def one_order_line(world: World, key: str) -> None:
    (order,) = placed_items(world, 1)
    got = {i["listingId"] for i in order.get("items", [])}
    assert got == {cs.ctx(world)["listings"][key]}, order


@then(parsers.parse('the cs cart afterwards lists the lines "{lines}" only'))
def cart_lists(world: World, lines: str) -> None:
    want = {cs.ctx(world)["listings"][k] for k in keys(lines)}
    got = {i["listingId"] for i in cs.cart_items(token(world))}
    assert got == want, (got, want)
    open_cart(world)
    cart = world.page.get_by_test_id("cart-shop-group")
    for key in keys(lines):
        expect(cart.get_by_text(cs.ctx(world)["titles"][key]).first).to_be_visible(
            timeout=timeouts.DEFAULT
        )
