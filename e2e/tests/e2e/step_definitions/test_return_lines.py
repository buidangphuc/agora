# ruff: noqa: F811
"""Binds order/return_lines.feature (lines-in-the-apps)."""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, scenarios, then, when

from src.constants import PageName, timeouts
from src.core.base_page import goto_streamed
from tests.e2e.step_definitions.prm_rma_steps import prm  # noqa: F401  (fixture)
from tests.e2e.step_definitions.prm_rma_ui_steps import _returns_page, _sign_in
from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import parcel_support
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.world import World

scenarios("order/return_lines.feature")

STOCK = 200
PRICE = 100_000


@given(parsers.re(r'"(?P<b>\w+)" has a delivered order of (?P<qty>\d+) units?, paid online'))
def delivered_order(prm, b, qty):
    seller = r.o.register(prm, "seller", "seller")
    r.o.create_listing(prm, "L", seller, STOCK, price=PRICE)
    buyer = p.buyer(prm, b)
    order_id, _ = p.place_and_pay(prm, buyer, "L", int(qty))
    ol.ship(prm, order_id, seller)
    parcel_support.deliver((order_id, buyer.token))
    order = r.o.get_order(prm, buyer, order_id)
    prm.orders["order"] = order_id
    prm.data.update(
        buyer=buyer,
        sold=int(qty),
        title=order["items"][0]["title"],
        total=int(order["totalAmount"]),
        fee=int(order.get("shippingFee", 0)),
    )


def _undo(prm) -> dict:
    body = {"orderId": prm.orders["order"]}
    (undo,) = r.ok(r.post(prm, prm.actors["seller"], r.ORDER, "ListOrderUndos", body)).get(
        "undos", []
    )
    return undo


@when(parsers.parse('"{b}" claims 1 unit as defective in the browser'))
def claims_in_the_browser(world: World, prm, b):
    _sign_in(world, prm.actors[b])
    base = world.settings.base_url.rstrip("/")
    goto_streamed(world.page, f"{base}/account/orders/{prm.orders['order']}")
    page = world.get_page(PageName.ORDER_DETAIL)
    expect(page.rma_refund_button).to_be_visible(timeout=timeouts.NAVIGATION)
    page.wait_until_interactive(page.rma_refund_button)
    page.open_rma_modal()
    page.rma_reason_select.select_option("DEFECTIVE")
    page.add_return_unit(prm.data["title"])
    page.rma_confirm_button.click()
    expect(page.rma_success_alert).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.rma_dialog).to_have_count(0)
    prm.data["returns"]["claim"] = _undo(prm)["returnId"]


@when(parsers.parse('"{b}" claims all goods as not received, without goods'))
def claims_without_goods(prm, b):
    claim = r.amount_claim(prm.data["total"] - prm.data["fee"], r.REASON_NOT_RECEIVED)
    assert prm.data["fee"] > 0, prm.data
    asked = r.ok(r.send_claim(prm, prm.actors[b], prm.orders["order"], claim))
    prm.data["returns"]["claim"] = asked["returnRequest"]["id"]


@when(parsers.parse('"{b}" asks for a return of the same unit'))
def asks_for_the_unit(prm, b):
    prm.responses["return"] = r.request_units(prm, prm.actors[b], prm.orders["order"], 1)


@then(parsers.parse('the return is refused with "{reason}"'))
def refused_with(prm, reason):
    resp = prm.responses["return"]
    assert resp.status_code == 400 and ad.carries_reason(resp, reason), resp.text


@when("the seller approves and refunds the claim")
def approves_and_refunds(prm):
    seller, return_id = prm.actors["seller"], prm.data["returns"]["claim"]
    r.approve(prm, seller, return_id)
    r.ok(r.decide_return(prm, seller, return_id, r.REFUND_NOW))


@when("the seller says in the browser that 1 unit can be sold again")
def says_in_the_browser(world: World, prm):
    r.o.wait_stock(prm, "L", STOCK - prm.data["sold"])
    _sign_in(world, prm.actors["seller"])
    world.navigate_to(PageName.SELLER_ORDER_RETURNS, order_id=prm.orders["order"])
    _returns_page(world).record_goods_back(prm.data["returns"]["claim"], prm.data["title"], 1)


@then("the stock of the product is one higher than after the sale")
def one_higher(prm):
    r.o.wait_stock(prm, "L", STOCK - prm.data["sold"] + 1)


@then("the buyer and the seller read the product with 1 unit")
def both_read_the_line(world: World, prm):
    line = re.compile(re.escape(prm.data["title"]) + r"( \([^)]*\))? × 1")
    order_id = prm.orders["order"]
    for actor, base, path, card in (
        (prm.data["buyer"], world.settings.base_url, "/account/orders/", "undo-card"),
        (prm.actors["seller"], world.settings.seller_base_url, "/seller/orders/", "seller-return"),
    ):
        _sign_in(world, actor)
        goto_streamed(world.page, f"{base.rstrip('/')}{path}{order_id}?tab=returns")
        shown = world.page.get_by_test_id(card).filter(visible=True)
        expect(shown).to_contain_text(line, timeout=timeouts.NAVIGATION)


@then("the payment has the goods back and not the shipping fee")
def goods_back_without_the_fee(prm):
    goods = prm.data["total"] - prm.data["fee"]
    r.wait_refunded(prm, prm.data["buyer"], prm.orders["order"], goods, r.PAY_PARTIAL)


@then("the stock of the product does not change")
def stock_unchanged(prm):
    r.o.wait_stock(prm, "L", STOCK - prm.data["sold"], stay=5)


@then("the seller is not asked what can be sold again")
def not_asked(prm):
    undo = _undo(prm)
    assert undo.get("stockState") == "UNDO_STOCK_STATE_NONE", undo
    assert "UNDO_ACTION_RECORD_GOODS_BACK" not in undo.get("allowedActions", []), undo
