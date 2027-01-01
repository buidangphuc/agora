from __future__ import annotations

import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions.checkout_xu_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import xu_support as xu

WAIT_S = 30.0


def _balance(oic, shop: str) -> int:  # noqa: F811
    body = s.ok(s.post(oic, oic.actors[shop], s.PAYMENT, "GetWalletBalance", {}))
    return xu.number(body, "balance")


def _wait_balance(oic, shop: str, reached) -> int:  # noqa: F811
    deadline = time.monotonic() + WAIT_S
    got = _balance(oic, shop)
    while not reached(got) and time.monotonic() < deadline:
        time.sleep(0.5)
        got = _balance(oic, shop)
    assert reached(got), f"{shop} has a balance of {got}"
    return got


def _buy(oic, name: str, shop: str, amount: int | None, quantity: int = 1) -> dict:  # noqa: F811
    buyer = oic.actors[name]
    s.add_to_cart(oic, buyer, shop, quantity)
    if amount is None:
        plain = s.ok(s.post(oic, buyer, s.ORDER, "PreviewCheckout", {}))
        amount = xu.number(plain, "totalAmount")
    quote = s.ok(s.post(oic, buyer, s.ORDER, "PreviewCheckout", {"xuAmount": amount}))
    assert xu.number(quote, "xuAmount") == amount, quote
    body = {
        "paymentMethod": s.ONLINE,
        "xuAmount": amount,
        "expectedTotalAmount": xu.number(quote, "totalAmount"),
    }
    orders = s.ok(s.post(oic, buyer, s.ORDER, "CreateOrder", body))["orders"]
    assert len(orders) == 1, orders
    oic.orders[shop] = orders[0]["id"]
    return orders[0]


@given(parsers.parse('shops "{a}", "{b}" and "{c}" that each sell an item of {price:d} dong'))
def given_shops(oic, a: str, b: str, c: str, price: int) -> None:  # noqa: F811
    for shop in (a, b, c):
        s.create_listing(oic, shop, s.register(oic, shop, "seller"), 5, price=price)


@when(parsers.parse('"{name}" buys the item of "{shop}" and pays all of it with xu'))
def when_all_xu(oic, name: str, shop: str) -> None:  # noqa: F811
    order = _buy(oic, name, shop, None)
    assert order["paymentMethod"] == "PAYMENT_METHOD_NOT_NEEDED", order
    assert xu.number(order, "totalAmount") == 0, order


@then(parsers.parse('the order of "{shop}" becomes paid and asked for no payment'))
def then_paid(oic, shop: str) -> None:  # noqa: F811
    buyer = oic.actors["bo"]
    s.wait_status(oic, buyer, oic.orders[shop], s.PAID)
    refused = s.post(oic, buyer, s.PAYMENT, "StartPayment", {"orderIds": [oic.orders[shop]]})
    assert s.code_of(refused) == "failed_precondition", refused.text


@when(
    parsers.parse('"{name}" buys the item of "{shop}" with {amount:d} xu and pays the rest online')
)
def when_mixed(oic, name: str, shop: str, amount: int) -> None:  # noqa: F811
    order = _buy(oic, name, shop, amount)
    s.put_in_status(oic, order["id"], oic.actors[name], oic.actors[shop], s.PAID)


@when(
    parsers.parse(
        '"{name}" buys {quantity:d} units of the item of "{shop}" with {amount:d} xu and pays the rest online'
    )
)
def when_mixed_units(oic, name: str, quantity: int, shop: str, amount: int) -> None:  # noqa: F811
    order = _buy(oic, name, shop, amount, quantity)
    s.put_in_status(oic, order["id"], oic.actors[name], oic.actors[shop], s.PAID)


@then(parsers.parse('the shops "{a}", "{b}" and "{c}" have the same balance above 0'))
def then_same(oic, a: str, b: str, c: str) -> None:  # noqa: F811
    want = _wait_balance(oic, c, lambda got: got > 0)
    for shop in (a, b):
        _wait_balance(oic, shop, lambda got: got == want)


@when(parsers.parse('"{name}" cancels the order of "{shop}"'))
def when_cancel(oic, name: str, shop: str) -> None:  # noqa: F811
    s.ok(s.post(oic, oic.actors[name], s.ORDER, "CancelOrder", {"id": oic.orders[shop]}))


@then(parsers.parse('the shop "{shop}" has a balance of {amount:d}'))
def then_shop_balance(oic, shop: str, amount: int) -> None:  # noqa: F811
    _wait_balance(oic, shop, lambda got: got == amount)
