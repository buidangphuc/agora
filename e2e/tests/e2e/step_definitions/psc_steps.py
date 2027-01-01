"""Steps for payment-settlement-commission (initiative monetization).

Black box through the gateway: orders are placed with real shop and platform vouchers and paid
online, the seller's ledger is read with `ListLedgerEntries`, the breakdown with
`GetOrderStatement`, replays through the real `order.events` topic. Built on the multishop checkout
steps (vouchers, cart, placing) and the payment-ledger steps (`plp_steps`): one world serves both, `plp` is an alias of `msw`.
Amounts the spec states for a 30000 shipping fee follow the stack's quoted fee (20000) here: the
commission base excludes shipping, so commissions match the spec; payments and credits are
compared with the order's own total.
"""

from __future__ import annotations

import pytest
from pytest_bdd import given, parsers, then

from tests.e2e.step_definitions.order_multishop_checkout_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.order_multishop_checkout_steps import _placed, _req
from tests.e2e.step_definitions.order_multishop_checkout_steps import place as _place_when
from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import (
    _last,
    _record_paid,
    _seller,
    any_step,
)
from tests.e2e.step_definitions.prm_pay_steps import *  # noqa: F401,F403
from tests.e2e.support import multishop_support as ms
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import plp_support as p


@pytest.fixture
def plp(msw):
    msw.data.update(paid=[], credited=[])
    return msw


def _facts(w: o.OicWorld) -> dict:
    return w.data["psc"]


@given(parsers.parse('"{label}" places the order with the same selection'))
def places_given(msw, label):
    _req(msw, label)["method"] = o.ONLINE
    _place_when(msw, label)


@any_step(parsers.parse('the seller of shop "{shop}" is the settling seller'))
def settling_seller(plp, shop):
    plp.actors["seller"] = plp.actors[f"shop-{shop}"]
    plp.data["balance0"] = p.balance(plp, _seller(plp))


@any_step(parsers.parse('"{label}" pays the first placed order online and the seller is credited'))
def pay_first_credited(plp, label):
    buyer = plp.actors[label]
    order_id = _placed(plp, label)[0]["id"]
    tx_id = p.pay(plp, buyer, order_id)
    o.wait_status(plp, buyer, order_id, o.PAID)
    order = o.get_order(plp, buyer, order_id)
    total = ms.n(order.get("totalAmount"))
    credit = total + ms.n(order.get("platformDiscountAmount"))
    plp.data["psc"] = {"order": order_id, "total": total, "credit": credit, "buyer": label}
    _record_paid(plp, "shop-A", total, order_id, tx_id)
    plp.data["last_rows"] = p.wait_rows(plp, _seller(plp), p.SETTLEMENT, credit, 1)
    plp.data["credited"].append(credit)


# ── GetOrderStatement ────────────────────────────────────────────────────
@any_step("the seller reads the statement of the order")
def reads_statement(plp):
    resp = o.post(
        plp, _seller(plp), o.PAYMENT, "GetOrderStatement", {"orderId": plp.orders["order"]}
    )
    plp.responses["last"] = resp


@then(
    parsers.parse(
        "the statement totals COMMISSION {commission:d}, COMMISSION_REVERSAL {reversed_:d} "
        "and REFUND_DEDUCTION {deducted:d} at {rate:d} bps"
    )
)
def statement_totals(plp, commission, reversed_, deducted, rate):
    body = o.ok(_last(plp))
    got = {
        t["type"].removeprefix("WALLET_TRANSACTION_TYPE_"): int(t.get("amount", 0))
        for t in body.get("totals", [])
    }
    want = {
        "ORDER_SETTLEMENT": plp.data["psc"]["credit"],
        "COMMISSION": commission,
        "COMMISSION_REVERSAL": reversed_,
        "REFUND_DEDUCTION": deducted,
    }
    assert got == want, body
    assert body.get("commissionRateBps") == rate, body


@then("the net of the statement equals the seller's balance growth")
def statement_net_is_balance(plp):
    net = int(o.ok(_last(plp)).get("net", 0))
    grew = p.balance(plp, _seller(plp)) - plp.data["balance0"]
    assert net == grew, f"net {net}, balance grew by {grew}: {p.ledger(plp, _seller(plp))}"
