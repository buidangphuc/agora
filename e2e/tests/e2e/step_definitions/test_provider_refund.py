# ruff: noqa: F811
"""Binds payment/provider_refund.feature (change provider-refunds)."""

from __future__ import annotations

import time
import uuid
from collections.abc import Callable
from urllib.parse import parse_qs

from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as s

scenarios("payment/provider_refund.feature")

SUCCEEDED = "PROVIDER_REFUND_STATUS_SUCCEEDED"
FAILED = "PROVIDER_REFUND_STATUS_FAILED"


def _pay(oic) -> str:
    body = {"attemptId": oic.data["attempt"], "outcome": "MOCK_PAYMENT_OUTCOME_SUCCESS"}
    done = s.ok(s.post(oic, oic.actors["buyer"], s.PAYMENT, "CompleteMockPayment", body))
    return parse_qs(done["callbackQuery"])["txn_id"][0]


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


def _admin_refund(oic, match: Callable[[dict], bool], **filters) -> dict | None:
    cursor = ""
    while True:
        body = {**filters, "page": {"cursor": cursor, "pageSize": 100}}
        res = s.ok(s.post(oic, oic.actors["admin"], s.PAYMENT, "ListProviderRefunds", body))
        for row in res.get("refunds", []):
            if match(row):
                return row
        cursor = (res.get("page") or {}).get("nextCursor", "")
        if not cursor:
            return None


@given("a refund buyer has paid an online order at the mock provider")
def given_paid(oic):
    oic.actors["seller"] = s.register(oic, "seller", "seller")
    s.create_listing(oic, "item", oic.actors["seller"], 5)
    buyer = s.register(oic, "buyer", "buyer")
    oic.actors["admin"] = s.login_admin(oic)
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


@when("the refund buyer pays the same attempt again")
def when_pay_again(oic):
    oic.data["second"] = _pay(oic)


@then("the admin list shows the second payment as returned and the order stays paid")
def then_returned(oic):
    def returned():
        return _admin_refund(
            oic,
            lambda r: r["providerTxnId"] == oic.data["second"] and r.get("status") == SUCCEEDED,
            unmatchedOnly=True,
        )

    row = _wait(returned, "the second payment was never returned")
    assert row["unmatchedReason"] == "UNMATCHED_MONEY_REASON_DUPLICATE_PAYMENT", row
    assert row["amount"] == _payment(oic)["amount"], row
    assert s.order_status(oic, oic.actors["buyer"], oic.orders["order"]) == s.PAID


@when(parsers.parse("the seller refunds {amount:d} of the order"))
def when_refund(oic, amount):
    key = f"e2e-{uuid.uuid4().hex}"
    body = {
        "paymentId": oic.orders["order"],
        "amount": amount,
        "reason": "e2e",
        "refundId": key,
    }
    s.ok(s.post(oic, oic.actors["seller"], s.PAYMENT, "RefundPayment", body))
    oic.data["refund"] = f"rpc:{key}"


def _own(oic) -> Callable[[dict], bool]:
    return lambda r: r["id"] == oic.data["refund"]


@then("the admin list shows the refund as failed")
def then_failed(oic):
    row = _wait(lambda: _admin_refund(oic, _own(oic), status=FAILED), "no failed refund", 90)
    assert row["tries"] == 10, row


@when("the admin sends the refund again")
def when_retry(oic):
    body = {"id": oic.data["refund"], "resolution": "PROVIDER_REFUND_RESOLUTION_RETRY"}
    s.ok(s.post(oic, oic.actors["admin"], s.PAYMENT, "ResolveProviderRefund", body))


@then("the provider confirms the refund")
def then_confirmed(oic):
    _wait(lambda: _admin_refund(oic, _own(oic), status=SUCCEEDED), "the refund never succeeded")
