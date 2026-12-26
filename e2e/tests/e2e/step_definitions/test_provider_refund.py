# ruff: noqa: F811
"""Binds payment/provider_refund.feature (change provider-refunds)."""

from __future__ import annotations

import time
from collections.abc import Callable

from pytest_bdd import given, scenarios, then, when

from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as s

scenarios("payment/provider_refund.feature")

SUCCEEDED = "PROVIDER_REFUND_STATUS_SUCCEEDED"


def _pay(oic) -> None:
    body = {"attemptId": oic.data["attempt"], "outcome": "MOCK_PAYMENT_OUTCOME_SUCCESS"}
    s.ok(s.post(oic, oic.actors["buyer"], s.PAYMENT, "CompleteMockPayment", body))


def _wait(read: Callable[[], dict | None], what: str, timeout: float = 60) -> dict:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        found = read()
        if found:
            return found
        time.sleep(1)
    raise AssertionError(what)


def _payment(oic) -> dict:
    body = {"orderId": oic.orders["order"]}
    return s.ok(s.post(oic, oic.actors["buyer"], s.PAYMENT, "GetPayment", body))["transaction"]


@given("a refund buyer has paid an online order at the mock provider")
def given_paid(oic):
    oic.actors["seller"] = s.register(oic, "seller", "seller")
    s.create_listing(oic, "item", oic.actors["seller"], 5)
    buyer = s.register(oic, "buyer", "buyer")
    order_id = s.place_order(oic, buyer, "item", 1, method=s.ONLINE)
    oic.orders["order"] = order_id
    started = s.ok(s.post(oic, buyer, s.PAYMENT, "StartPayment", {"orderIds": [order_id]}))
    oic.data["attempt"] = started["attempt"]["id"]
    _pay(oic)
    s.wait_status(oic, buyer, order_id, s.PAID)


@when("the refund buyer cancels the paid order")
def when_cancel(oic):
    body = {"id": oic.orders["order"], "reasonCode": "CANCEL_REASON_CHANGED_MIND"}
    s.ok(s.post(oic, oic.actors["buyer"], s.ORDER, "CancelOrder", body))


@then("the payment lists one refund of the whole amount that the provider confirmed")
def then_refunded(oic):
    def confirmed():
        tx = _payment(oic)
        done = [r for r in tx.get("refunds", []) if r.get("providerStatus") == SUCCEEDED]
        return tx if done else None

    tx = _wait(confirmed, "the provider never confirmed the refund")
    assert [r["amount"] for r in tx["refunds"]] == [tx["amount"]], tx
