from __future__ import annotations

from pytest_bdd import parsers, then, when

from tests.e2e.step_definitions.checkout_xu_steps import _wait_balance as wait_xu
from tests.e2e.step_definitions.xu_settlement_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.xu_settlement_steps import _wait_balance as wait_money
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import prm_rma_support as rma
from tests.e2e.support import xu_support as xu

START_XU = 200000


@when(parsers.parse('"{name}" buys the item of "{shop}" for cash on delivery with {amount:d} xu'))
def when_cod(oic, name: str, shop: str, amount: int) -> None:  # noqa: F811
    buyer = oic.actors[name]
    s.add_to_cart(oic, buyer, shop, 1)
    quote = s.ok(s.post(oic, buyer, s.ORDER, "PreviewCheckout", {"xuAmount": amount}))
    body = {
        "paymentMethod": s.COD,
        "xuAmount": amount,
        "expectedTotalAmount": xu.number(quote, "totalAmount"),
    }
    orders = s.ok(s.post(oic, buyer, s.ORDER, "CreateOrder", body))["orders"]
    assert len(orders) == 1 and xu.number(orders[0], "xuAmount") == amount, orders
    oic.orders[shop] = orders[0]["id"]


@when(parsers.parse('the shop "{shop}" ships and completes the order'))
def when_complete(oic, shop: str) -> None:  # noqa: F811
    s.put_in_status(oic, oic.orders[shop], oic.actors["bo"], oic.actors[shop], s.COMPLETED)


@when(
    parsers.parse(
        '"{name}" returns {amount:d} of the order of "{shop}" and the shop says it paid outside the system'
    )
)
def when_settled(oic, name: str, amount: int, shop: str) -> None:  # noqa: F811
    buyer, seller = oic.actors[name], oic.actors[shop]
    asked = rma.new_return(oic, buyer, oic.orders[shop], amount)
    rma.approve(oic, seller, asked["id"])
    s.ok(rma.set_return_status(oic, seller, asked["id"], "RETURN_STATUS_SETTLED_OUTSIDE"))
    oic.data["cod_return"] = amount


@then(parsers.parse('the xu of that return are back with "{name}" and off the balance of "{shop}"'))
def then_share(oic, name: str, shop: str) -> None:  # noqa: F811
    order = s.get_order(oic, oic.actors[name], oic.orders[shop])
    total, used = xu.number(order, "totalAmount"), xu.number(order, "xuAmount")
    back = used * oic.data["cod_return"] // (total + used)
    wait_xu(oic, name, START_XU - used + back)
    wait_money(oic, shop, lambda got: got == used - back)
