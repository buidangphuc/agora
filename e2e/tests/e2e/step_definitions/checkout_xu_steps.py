from __future__ import annotations

import time
import uuid

from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import xu_support as xu

WAIT_S = 20.0


def _wait_balance(oic, name: str, want: int) -> None:  # noqa: F811
    actor = oic.actors[name]
    deadline = time.monotonic() + WAIT_S
    got = xu.number(xu.my_xu(oic, actor), "balanceXu")
    while got != want and time.monotonic() < deadline:
        time.sleep(0.5)
        got = xu.number(xu.my_xu(oic, actor), "balanceXu")
    assert got == want, f"{name} has {got} xu, want {want}"


def _cancel(oic, name: str, order: dict) -> None:  # noqa: F811
    s.ok(s.post(oic, oic.actors[name], s.ORDER, "CancelOrder", {"id": order["id"]}))


@given(parsers.parse('a buyer "{name}" with {amount:d} xu'))
def given_buyer(oic, name: str, amount: int) -> None:  # noqa: F811
    actor = s.register(oic, name, "buyer")
    s.ensure_address(oic, actor)
    xu.first_purchase(oic, actor)
    xu.publish_reward(uuid.uuid4().hex, actor.user_id, amount)
    _wait_balance(oic, name, amount)


@given(
    parsers.parse('three shops with items of {a:d}, {b:d} and {c:d} dong in the cart of "{name}"')
)
def given_shops(oic, a: int, b: int, c: int, name: str) -> None:  # noqa: F811
    for i, price in enumerate((a, b, c)):
        seller = s.register(oic, f"xu-shop-{i}", "seller")
        s.create_listing(oic, f"xu-{i}", seller, 5, price=price)
        s.add_to_cart(oic, oic.actors[name], f"xu-{i}", 1)


@when(parsers.parse('"{name}" checks out online with {amount:d} xu'))
def when_checkout(oic, name: str, amount: int) -> None:  # noqa: F811
    actor = oic.actors[name]
    quote = s.ok(s.post(oic, actor, s.ORDER, "PreviewCheckout", {"xuAmount": amount}))
    assert quote.get("xuAvailable") is True, quote
    assert xu.number(quote, "xuAmount") == amount, quote
    body = {
        "paymentMethod": s.ONLINE,
        "xuAmount": amount,
        "expectedTotalAmount": quote["totalAmount"],
    }
    oic.data["xu_orders"] = s.ok(s.post(oic, actor, s.ORDER, "CreateOrder", body))["orders"]


@then(parsers.parse("the three orders carry {amount:d} xu together and each adds up"))
def then_split(oic, amount: int) -> None:  # noqa: F811
    orders = oic.data["xu_orders"]
    assert len(orders) == 3, orders
    assert sum(xu.number(o, "xuAmount") for o in orders) == amount, orders
    for o in orders:
        value = xu.number(o, "itemsSubtotal") + xu.number(o, "shippingFee")
        value -= xu.number(o, "discountAmount") + xu.number(o, "xuAmount")
        assert value == xu.number(o, "totalAmount"), o


@then(parsers.parse('"{name}" is left with {amount:d} xu'))
def then_balance(oic, name: str, amount: int) -> None:  # noqa: F811
    _wait_balance(oic, name, amount)
    oic.data["xu_left"] = amount


@when(parsers.parse('"{name}" cancels the first of these orders'))
def when_cancel_first(oic, name: str) -> None:  # noqa: F811
    _cancel(oic, name, oic.data["xu_orders"][0])


@then(parsers.parse('"{name}" has back only the xu of that order'))
def then_share_back(oic, name: str) -> None:  # noqa: F811
    share = xu.number(oic.data["xu_orders"][0], "xuAmount")
    _wait_balance(oic, name, oic.data["xu_left"] + share)


@when(parsers.parse('"{name}" cancels the other two orders'))
def when_cancel_rest(oic, name: str) -> None:  # noqa: F811
    for order in oic.data["xu_orders"][1:]:
        _cancel(oic, name, order)
