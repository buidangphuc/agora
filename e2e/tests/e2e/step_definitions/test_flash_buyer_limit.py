# ruff: noqa: F811
"""Binds order/flash_buyer_limit.feature (flash-sale-buyer-limit)."""

from __future__ import annotations

import base64
import json

from pytest_bdd import given, parsers, scenarios, then, when

from src.api.services import CartService
from tests.e2e.flows.oic_inv_flow import poll
from tests.e2e.step_definitions import order_advertised_price_steps as adv
from tests.e2e.step_definitions.order_advertised_price_steps import *  # noqa: F401,F403
from tests.e2e.support import flash_hold_support as fh
from tests.e2e.support import flash_support as fs
from tests.e2e.support.world import World

scenarios("order/flash_buyer_limit.feature")

REASON = "FLASH_BUYER_LIMIT"


def _cart(world: World, label: str) -> CartService:
    return adv._svc(world, CartService, adv._buyer(world, label).token)


def _unit_price_of_one_more(world: World, label: str) -> int:
    cart = _cart(world, label)
    cart.clear_cart()
    cart.add_to_cart(adv._x(world)["listing"], 1)
    return int(cart.get_cart()["cart"]["items"][0]["unitPrice"])


@given(
    parsers.parse(
        "an active flash campaign on the listing with sale price {price:d}, stock cap {cap:d} "
        "and {limit:d} units per buyer"
    )
)
def limited_campaign(world: World, price: int, cap: int, limit: int) -> None:
    st = adv._x(world)
    campaign = fh.seed_flash_campaign(
        st["seller"].token, st["listing"], cap, price, per_buyer_limit=limit
    )
    st.update(campaign=campaign, sale=price, cap=cap, sold_before=fs.flash_sold(campaign))


@then(parsers.parse('the order of "{label}" is refused because {allowed:d} units are allowed'))
def refused_over_the_limit(world: World, label: str, allowed: int) -> None:
    st = adv._x(world)
    err = st["errors"].get(label)
    assert err is not None, f"the order was placed: {st['orders'].get(label)}"
    details = [
        base64.b64decode(d["value"] + "=" * (-len(d["value"]) % 4))
        for d in json.loads(err.body).get("details", [])
    ]
    allows = b"\n\x07allowed\x12" + bytes([len(str(allowed))]) + str(allowed).encode()
    assert any(REASON.encode() in d and allows in d for d in details), err.body
    assert fs.flash_remaining(st["campaign"]) == st["cap"], "the refused order holds sale stock"


@when(parsers.parse('"{label}" lowers the cart to {qty:d} units and places the order'))
def lowers_and_places(world: World, label: str, qty: int) -> None:
    cart = _cart(world, label)
    cart.clear_cart()
    cart.add_to_cart(adv._x(world)["listing"], qty)
    adv._place(world, label)


@then(parsers.parse('the next line of "{label}" has the unit price {price:d}'))
def next_line_price(world: World, label: str, price: int) -> None:
    assert poll(
        lambda: _unit_price_of_one_more(world, label) == price, timeout_s=10
    ), f"unit price {_unit_price_of_one_more(world, label)}, want {price}"
