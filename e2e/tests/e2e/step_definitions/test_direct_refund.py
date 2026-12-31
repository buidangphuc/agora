# ruff: noqa: F811
"""Binds order/direct_refund.feature (direct-refund-event)."""

from __future__ import annotations

from pytest_bdd import parsers, scenarios, then, when

from tests.e2e.step_definitions.net_order_facts_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.net_order_facts_steps import nof  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import order_work_support as feed
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r

scenarios("order/direct_refund.feature")

TITLE = "Đơn hàng được chấp nhận hoàn tiền"


@when(parsers.parse("the seller refunds {amount:d} of that order directly"))
def refund_directly(nof, amount):
    o.ok(p.refund(nof, nof.actors["seller"], nof.data["last"], amount))


@then(parsers.parse("the order carries a direct refund of {amount:d}"))
def order_carries_the_refund(nof, amount):
    order = o.get_order(nof, nof.actors["seller"], nof.data["last"])
    assert int(order.get("directRefundedAmount", 0)) == amount, order


@then(parsers.parse('"{b}" is told once that {amount:d} was refunded'))
def buyer_is_told_once(nof, b, amount):
    buyer, link = nof.actors[b], f"/account/orders/{nof.data['last']}"
    assert feed.wait_count(nof, buyer, title=TITLE, link=link), feed.feed(nof, buyer)
    found = feed.settle(nof, buyer, title=TITLE, link=link)
    assert len(found) == 1 and str(amount) in found[0]["body"], found


@then("a return of the whole order is refused and one without an amount asks for the rest")
def return_asks_for_the_rest(nof):
    buyer, order_id = nof.actors["b1"], nof.data["last"]
    order = o.get_order(nof, buyer, order_id)
    total, refunded = int(order["totalAmount"]), int(order["directRefundedAmount"])
    refused = r.request_return(nof, buyer, order_id, total)
    assert refused.status_code == 400, refused.text
    ret = o.ok(r.request_return(nof, buyer, order_id, None))["returnRequest"]
    assert int(ret["refundAmount"]) == total - refunded, ret
