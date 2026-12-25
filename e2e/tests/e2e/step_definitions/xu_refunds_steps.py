from __future__ import annotations

from pytest_bdd import parsers, then, when

from tests.e2e.step_definitions.checkout_xu_steps import _wait_balance as wait_xu
from tests.e2e.step_definitions.xu_settlement_steps import *  # noqa: F401,F403
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import prm_rma_support as rma
from tests.e2e.support import xu_support as xu

START_XU = 300000


def _refund(oic, shop: str, name: str, amount: int | None) -> None:  # noqa: F811
    buyer, seller, order_id = oic.actors[name], oic.actors[shop], oic.orders[shop]
    if s.order_status(oic, buyer, order_id) == s.PAID:
        body = {"id": order_id, "status": s.SHIPPED}
        s.ok(s.post(oic, seller, s.ORDER, "UpdateOrderStatus", body))
    asked = s.ok(rma.request_return(oic, buyer, order_id, amount))["returnRequest"]
    rma.approve(oic, seller, asked["id"])
    s.ok(rma.set_return_status(oic, seller, asked["id"], rma.REFUNDED))


@when(parsers.parse('the shop "{shop}" refunds a return of {amount:d} for "{name}"'))
def when_return(oic, shop: str, amount: int, name: str) -> None:  # noqa: F811
    _refund(oic, shop, name, amount)


@when(parsers.parse('the shop "{shop}" refunds a return of the rest for "{name}"'))
def when_return_rest(oic, shop: str, name: str) -> None:  # noqa: F811
    _refund(oic, shop, name, None)


@then(
    parsers.parse(
        'the payment of "{shop}" has {amount:d} back in money and xu, and "{name}" has these xu'
    )
)
def then_part_back(oic, shop: str, amount: int, name: str) -> None:  # noqa: F811
    buyer, order_id = oic.actors[name], oic.orders[shop]
    order = s.get_order(oic, buyer, order_id)
    total, used = xu.number(order, "totalAmount"), xu.number(order, "xuAmount")
    back = used * amount // (total + used)
    paid = rma.wait_refunded(oic, buyer, order_id, amount - back, rma.PAY_PARTIAL)
    assert xu.number(paid, "refundedXu") == back, paid
    wait_xu(oic, name, START_XU - used + back)


@then(parsers.parse('the payment of "{shop}" is refunded in full, and "{name}" has {amount:d} xu'))
def then_all_back(oic, shop: str, name: str, amount: int) -> None:  # noqa: F811
    buyer, order_id = oic.actors[name], oic.orders[shop]
    total = xu.number(s.get_order(oic, buyer, order_id), "totalAmount")
    paid = rma.wait_refunded(oic, buyer, order_id, total, rma.PAY_REFUNDED)
    assert xu.number(paid, "refundedXu") == xu.number(paid, "xuAmount"), paid
    wait_xu(oic, name, amount)
