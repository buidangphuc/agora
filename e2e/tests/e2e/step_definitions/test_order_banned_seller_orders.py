"""Binds order/banned_seller_orders.feature (banned-seller-orders)."""

from __future__ import annotations

import time

from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import order_work_support as ow
from tests.e2e.support import prm_rma_support as rma
from tests.e2e.support import user_enforcement_support as ue

scenarios("order/banned_seller_orders.feature")

BANK = "PAYMENT_METHOD_MOCK_BANK"
COD = "PAYMENT_METHOD_COD"
REASON = "CANCEL_REASON_SELLER_UNAVAILABLE"
TITLE = "Đơn hàng đã bị hủy vì người bán không thể giao hàng"
EFFECT_S = 60.0
HOLD_S = 5 * ol.SWEEP_S


def _pay(oic, buyer: s.Actor, order_id: str) -> None:
    s.pay_order(oic, buyer, order_id)
    s.wait_status(oic, buyer, order_id, s.PAID)


def _wait_listing(oic, listing: str, status_code: int) -> None:
    body = {"id": oic.listings[listing]["id"]}
    deadline = time.monotonic() + EFFECT_S
    got = 0
    while time.monotonic() < deadline:
        got = s.post(oic, None, s.LISTING, "GetListing", body).status_code
        if got == status_code:
            return
        time.sleep(1)
    raise AssertionError(f"GetListing of {listing} answers {got}, expected {status_code}")


@given(parsers.parse('"{buyer}" has the shipped order "{slot}" for {qty:d} of "{listing}"'))
def given_shipped(oic, buyer, slot, qty, listing):
    b = oic.actors[buyer]
    oic.orders[slot] = ol.place(oic, b, listing, qty, COD)
    ol.ship(oic, oic.orders[slot], oic.listings[listing]["seller"])
    s.wait_status(oic, b, oic.orders[slot], s.SHIPPED)


@given(
    parsers.parse(
        '"{buyer}" has paid one checkout with the order "{first}" for {n:d} of "{a}"'
        ' and the order "{second}" for {m:d} of "{b}"'
    )
)
def given_paid_checkout(oic, buyer, first, n, a, second, m, b):
    actor = oic.actors[buyer]
    s.ok(s.post(oic, actor, s.CART, "ClearCart", {}))
    s.add_to_cart(oic, actor, a, n)
    s.add_to_cart(oic, actor, b, m)
    placed = s.ok(s.post(oic, actor, s.ORDER, "CreateOrder", {"paymentMethod": BANK})).get(
        "orders", []
    )
    by_seller = {o["sellerId"]: o["id"] for o in placed}
    assert len(placed) == 2 and len(by_seller) == 2, placed
    for slot, listing in ((first, a), (second, b)):
        oic.orders[slot] = by_seller[oic.listings[listing]["seller"].user_id]
        _pay(oic, actor, oic.orders[slot])


@given(parsers.parse('"{buyer}" has paid the order "{slot}" for {qty:d} of "{listing}"'))
def given_paid(oic, buyer, slot, qty, listing):
    b = oic.actors[buyer]
    oic.orders[slot] = ol.place(oic, b, listing, qty, BANK)
    _pay(oic, b, oic.orders[slot])


@given(
    parsers.parse('"{buyer}" has the cash-on-delivery order "{slot}" for {qty:d} of "{listing}"')
)
def given_cash(oic, buyer, slot, qty, listing):
    oic.orders[slot] = ol.place(oic, oic.actors[buyer], listing, qty, COD)


@given(parsers.parse('"{buyer}" has the unpaid online order "{slot}" for {qty:d} of "{listing}"'))
def given_unpaid(oic, buyer, slot, qty, listing):
    oic.orders[slot] = ol.place(oic, oic.actors[buyer], listing, qty, BANK)


@when(parsers.parse('the admin sets the seller "{seller}" to "{status}"'))
def when_status(oic, seller, status):
    admin = oic.actors.get("admin") or s.login_admin(oic)
    until = ue.in_future(3600) if status == "suspended" else None
    resp = ue.set_user_status(
        None, oic.actors[seller].user_id, status, "policy_violation", until, token=admin.token
    )
    assert resp.status_code == 200, f"SetUserStatus({status}): {resp.status_code} {resp.text}"


@then(
    parsers.parse(
        '"{buyer}" sees the orders "{x}", "{y}" and "{z}" Cancelled'
        " because the seller is unavailable"
    )
)
def then_cancelled(oic, buyer, x, y, z):
    b = oic.actors[buyer]
    for slot in (x, y, z):
        ol.wait_cancelled(oic, b, oic.orders[slot], EFFECT_S)
        assert ol.cancel_reason(oic, b, oic.orders[slot]) == REASON, slot


@then(parsers.parse('the payment of the order "{slot}" is refunded once in full'))
def then_refunded(oic, slot):
    b, order_id = oic.actors["b1"], oic.orders[slot]
    total = int(s.get_order(oic, b, order_id)["totalAmount"])
    tx = rma.wait_refunded(oic, b, order_id, total, "PAYMENT_STATUS_REFUNDED")
    assert len(tx.get("refunds", [])) == 1, tx


@then(
    parsers.parse(
        '"{buyer}" has exactly 1 cancel notification for each of the orders "{x}", "{y}" and "{z}"'
    )
)
def then_notified(oic, buyer, x, y, z):
    b = oic.actors[buyer]
    links = [f"/account/orders/{oic.orders[slot]}" for slot in (x, y, z)]
    for link in links:
        assert ow.wait_count(oic, b, title=TITLE, link=link), f"no notification for {link}"
    ow.settle(oic, b, title=TITLE, link=links[-1])
    for link in links:
        assert len(ow.matching(oic, b, title=TITLE, link=link)) == 1, link


@then(parsers.parse('"{buyer}" still sees the order "{slot}" Paid'))
def then_still_paid(oic, buyer, slot):
    s.stays_status(oic, oic.actors[buyer], oic.orders[slot], s.PAID)


@then(parsers.parse('"{buyer}" does not see the order "{slot}" Cancelled'))
def then_not_cancelled(oic, buyer, slot):
    got = s.order_status(oic, oic.actors[buyer], oic.orders[slot])
    assert got in (s.SHIPPED, s.COMPLETED), got


@then(parsers.parse('the listing "{listing}" is on sale again with stock {stock:d}'))
def then_on_sale(oic, listing, stock):
    _wait_listing(oic, listing, 200)
    s.wait_stock(oic, listing, stock, timeout=EFFECT_S, stay=HOLD_S)


@then(
    parsers.parse(
        'a new cash-on-delivery order of "{buyer}" for {qty:d} of "{listing}" stays Pending'
    )
)
def then_new_order_stays(oic, buyer, qty, listing):
    b = oic.actors[buyer]
    s.stays_status(oic, b, ol.place(oic, b, listing, qty, COD), s.PENDING, seconds=HOLD_S)


@then(parsers.parse('the listing "{listing}" leaves the store'))
def then_leaves_store(oic, listing):
    _wait_listing(oic, listing, 404)


@then(
    parsers.parse(
        'the order "{paid}" stays Paid and the order "{cash}" stays Pending for "{buyer}"'
    )
)
def then_kept(oic, paid, cash, buyer):
    b = oic.actors[buyer]
    s.stays_status(oic, b, oic.orders[paid], s.PAID, seconds=HOLD_S)
    s.stays_status(oic, b, oic.orders[cash], s.PENDING, seconds=1)
