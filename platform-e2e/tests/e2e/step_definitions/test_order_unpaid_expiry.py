"""Binds order/unpaid_expiry.feature (order-unpaid-expiry, q10-order-lifecycle)."""

from __future__ import annotations

import time

from pytest_bdd import parsers, scenarios, then, when

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import order_lifecycle_support as ol

scenarios("order/unpaid_expiry.feature")

_METHOD = {"MOCK_MOMO": "PAYMENT_METHOD_MOCK_MOMO", "COD": "PAYMENT_METHOD_COD"}


def _place(oic, buyer, listing, qty, method, slot):
    b = oic.actors[buyer]
    oic.orders[slot] = ol.place(oic, b, listing, qty, _METHOD[method])
    oic.data[f"{slot}:placed"] = time.monotonic()
    oic.data[f"{slot}:buyer"] = b


@when(parsers.parse('"{buyer}" places a {method} order for {qty:d} of "{listing}"'))
def when_place(oic, buyer, method, qty, listing):
    _place(oic, buyer, listing, qty, method, "order")


@then(parsers.parse('the stock of "{listing}" is {n:d}'))
def then_stock(oic, listing, n):
    s.wait_stock(oic, listing, n, timeout=ol.EXPIRY_WAIT_S if n == 10 else 10)


@then("the order is still Pending")
def then_still_pending(oic):
    assert s.order_status(oic, oic.data["order:buyer"], oic.orders["order"]) == s.PENDING


@when("the payment deadline passes without payment")
def when_deadline_passes(oic):
    ol.wait_cancelled(oic, oic.data["order:buyer"], oic.orders["order"], ol.EXPIRY_WAIT_S)


@then(parsers.parse('the order is Cancelled with cancel reason "{reason}"'))
def then_cancelled_reason(oic, reason):
    b, oid = oic.data["order:buyer"], oic.orders["order"]
    s.wait_status(oic, b, oid, s.CANCELLED, timeout=ol.EXPIRY_WAIT_S)
    assert ol.cancel_reason(oic, b, oid) == reason


@then(
    parsers.parse(
        "exactly one OrderCancelled is published for the order with previous status Pending"
        ' and reason "{reason}"'
    )
)
def then_cancelled_event(oic, reason):
    evs = ol.events_for(oic.orders["order"], ol.CANCELLED_TYPE, wait_s=20)
    assert len(evs) == 1, f"expected one OrderCancelled, got {evs}"
    assert evs[0].get("previous_status") == ol.STATUS_ENUM[s.PENDING]
    assert evs[0].get("reason_code") == ol.REASON_ENUM[reason], evs[0]
