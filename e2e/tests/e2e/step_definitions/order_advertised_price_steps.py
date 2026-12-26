"""Steps of order/advertised_price.feature (change order-advertised-price).

Black box through the gateway: a seller's listing, an owner-seeded flash campaign, buyers with an
address and a cart, CreateOrder / CancelOrder, and the campaign meters (`support/flash_support`).
"""

from __future__ import annotations

import uuid
from typing import Any

from pytest_bdd import given, parsers, then, when

from src.api.services import CartService, ListingService, OrderService
from src.api.services.base_service import GatewayError
from src.models import Listing
from tests.e2e.flows.oic_inv_flow import Actor, poll, register
from tests.e2e.support import flash_support as fs
from tests.e2e.support.world import World

_DEFAULT = "_default"


def _x(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("adv", {"buyers": {}, "orders": {}, "errors": {}})


def _svc(world: World, cls, token: str):
    svc = cls(token=token)
    world.add_cleanup(svc.close)
    return svc


def _buyer(world: World, label: str = _DEFAULT) -> Actor:
    return _x(world)["buyers"][label]


def _place(world: World, label: str) -> None:
    """CreateOrder (COD) for the buyer's cart; the orders or the error are recorded per buyer."""
    st = _x(world)
    buyer = _buyer(world, label)
    st["errors"].pop(label, None)
    try:
        res = _svc(world, OrderService, buyer.token).create_order(
            {"paymentMethod": "PAYMENT_METHOD_COD"}
        )
    except GatewayError as exc:
        st["errors"][label] = exc
        return
    st["orders"][label] = res.get("orders", [])


def _sold(world: World, campaign: str) -> int:
    return fs.flash_sold(_x(world)["seller"].token, campaign)


def _address(world: World, buyer: Actor) -> None:
    from src.api.services import AddressService

    _svc(world, AddressService, buyer.token).create_address(
        recipient_name="Nguyen Van A",
        phone="0912345678",
        street="29 Lieu Giai",
        is_default=True,
    )


# ── Given ────────────────────────────────────────────────────────────────
@given(parsers.parse("a seller's listing priced {price:d} with stock {stock:d}"))
def seller_listing(world: World, price: int, stock: int) -> None:
    seller = register(world, "seller")
    listing = Listing(title=f"[E2E][AdvPrice] {uuid.uuid4().hex[:8]}", price=price, stock=stock)
    listing_id = _svc(world, ListingService, seller.token).create_listing(listing)
    assert listing_id, "listing was not created"
    _x(world).update(seller=seller, listing=listing_id, regular=price)


@given(
    parsers.parse(
        "an active flash campaign on the listing with sale price {price:d} and stock cap {cap:d}"
    )
)
def flash_campaign(world: World, price: int, cap: int) -> None:
    st = _x(world)
    campaign = fs.create_campaign(st["seller"].token, st["listing"], price, cap)
    st.update(campaign=campaign, sale=price, cap=cap, sold_before=_sold(world, campaign))


@given(
    parsers.parse('a buyer "{label}" with a saved address and {qty:d} of the listing in the cart')
)
def named_buyer_with_cart(world: World, label: str, qty: int) -> None:
    buyer = register(world, "buyer")
    _address(world, buyer)
    _x(world)["buyers"][label] = buyer
    _svc(world, CartService, buyer.token).add_to_cart(_x(world)["listing"], qty)


# ── When ─────────────────────────────────────────────────────────────────


@when(parsers.parse('"{label}" places the order'))
def named_places(world: World, label: str) -> None:
    _place(world, label)


@when(parsers.parse('"{label}" cancels the order'))
def named_cancels(world: World, label: str) -> None:
    st = _x(world)
    orders = st["orders"].get(label)
    assert orders, f"{label} has no order to cancel (error: {st['errors'].get(label)})"
    _svc(world, OrderService, _buyer(world, label).token).cancel_order(orders[0]["id"], "adv-price")


# ── Then ─────────────────────────────────────────────────────────────────


def _item_price(orders: list[dict[str, Any]]) -> int:
    assert len(orders) == 1 and len(orders[0].get("items", [])) == 1, f"orders: {orders}"
    return int(orders[0]["items"][0].get("unitPrice", 0))


@then(parsers.parse('the order of "{label}" has item unit price {price:d}'))
def named_order_item_price(world: World, label: str, price: int) -> None:
    st = _x(world)
    assert label in st["orders"], f"CreateOrder of {label} failed: {st['errors'].get(label)}"
    assert _item_price(st["orders"][label]) == price, st["orders"][label]


@then(parsers.parse("the campaign's stock_sold is {n:d} higher"))
def sold_grows(world: World, n: int) -> None:
    st = _x(world)
    sold = poll(lambda: _sold(world, st["campaign"]) == st["sold_before"] + n, timeout_s=5)
    assert sold, f"stock_sold {_sold(world, st['campaign'])}, expected {st['sold_before'] + n}"


@then(
    parsers.parse(
        "the campaign's stock_sold decreases by {n:d} and the flash stock remaining is {remaining:d}"
    )
)
def sold_returns(world: World, n: int, remaining: int) -> None:
    st = _x(world)
    ok = poll(
        lambda: _sold(world, st["campaign"]) == st["sold_before"]
        and fs.flash_remaining(st["campaign"]) == remaining,
        timeout_s=10,
    )
    assert ok, (
        f"stock_sold {_sold(world, st['campaign'])} (before the order {st['sold_before']}), "
        f"remaining {fs.flash_remaining(st['campaign'])}, expected {remaining} after returning {n}"
    )
