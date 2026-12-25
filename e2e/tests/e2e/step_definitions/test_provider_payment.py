# ruff: noqa: F811
"""Binds payment/provider_payment.feature (change payment-provider-flow)."""

from __future__ import annotations

import time

import httpx
from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as s

scenarios("payment/provider_payment.feature")

_CALLBACK = "/api/payments/callback/mock"


def _attempt(oic) -> dict:
    body = {"attemptId": oic.data["attempt"]["id"]}
    return s.ok(s.post(oic, oic.actors["buyer"], s.PAYMENT, "GetPaymentAttempt", body))["attempt"]


def _complete(oic, outcome: str) -> None:
    done = s.ok(
        s.post(
            oic,
            oic.actors["buyer"],
            s.PAYMENT,
            "CompleteMockPayment",
            {
                "attemptId": oic.data["attempt"]["id"],
                "outcome": f"MOCK_PAYMENT_OUTCOME_{outcome}",
            },
        )
    )
    oic.data["callback"] = done["callbackQuery"]


@given("a provider buyer has an unpaid checkout with orders of two shops")
def given_two_orders(oic):
    for shop in ("shop-a", "shop-b"):
        s.create_listing(oic, shop, s.register(oic, shop, "seller"), 5)
    buyer = s.register(oic, "buyer", "buyer")
    s.ensure_address(oic, buyer)
    for shop in ("shop-a", "shop-b"):
        s.add_to_cart(oic, buyer, shop, 1)
    ids = s.order_ids(s.checkout(oic, buyer, method=s.ONLINE))
    assert len(ids) == 2, ids
    oic.orders["first"], oic.orders["second"] = ids


@when("the provider buyer starts one payment for both orders")
def when_start(oic):
    body = {"orderIds": [oic.orders["first"], oic.orders["second"]]}
    started = s.ok(s.post(oic, oic.actors["buyer"], s.PAYMENT, "StartPayment", body))
    oic.data["attempt"] = started["attempt"]
    assert started["redirectUrl"].endswith(started["attempt"]["id"]), started


@then("the attempt asks for the total of both orders")
def then_amount(oic):
    buyer = oic.actors["buyer"]
    totals = [
        int(s.get_order(oic, buyer, oic.orders[k])["totalAmount"]) for k in ("first", "second")
    ]
    assert int(oic.data["attempt"]["amount"]) == sum(totals), (oic.data["attempt"], totals)


@when("the provider buyer pays at the mock provider")
def when_pay(oic):
    _complete(oic, "SUCCESS")


@when("the provider refuses the payment")
def when_refused(oic):
    _complete(oic, "FAILURE")


@when("the provider buyer pays but the callback is lost")
def when_lost(oic):
    _complete(oic, "CALLBACK_LOST")


@when("the provider buyer cancels the second order")
def when_cancel(oic):
    s.ok(
        s.post(
            oic,
            oic.actors["buyer"],
            s.ORDER,
            "CancelOrder",
            {"id": oic.orders["second"], "reasonCode": "CANCEL_REASON_CHANGED_MIND"},
        )
    )


def _send_callback(oic, query: str) -> None:
    oic.responses["callback"] = httpx.get(f"{oic.gateway}{_CALLBACK}?{query}", timeout=15)


@when("the same callback arrives again at the gateway")
def when_repeat(oic):
    _send_callback(oic, oic.data["callback"])


@when("the callback arrives at the gateway as a paid one")
def when_forged(oic):
    _send_callback(oic, oic.data["callback"].replace("outcome=failed", "outcome=paid"))


@then(parsers.parse("the callback is answered with {status:d}"))
def then_answer(oic, status):
    got = oic.responses["callback"]
    assert got.status_code == status, got.text


@then("both provider orders become paid")
def then_both_paid(oic):
    for key in ("first", "second"):
        s.wait_status(oic, oic.actors["buyer"], oic.orders[key], s.PAID, timeout=40)


@then("both provider orders stay unpaid")
def then_both_unpaid(oic):
    time.sleep(3)
    for key in ("first", "second"):
        got = s.order_status(oic, oic.actors["buyer"], oic.orders[key])
        assert got == s.PENDING, (key, got)


@then("the attempt stays settled")
def then_settled(oic):
    attempt = _attempt(oic)
    assert attempt["status"] == "PAYMENT_ATTEMPT_STATUS_SETTLED", attempt
    assert {i["status"] for i in attempt["items"]} == {"PAYMENT_STATUS_PAID"}, attempt


@then("the first provider order becomes paid and the second stays cancelled")
def then_one_paid(oic):
    buyer = oic.actors["buyer"]
    s.wait_status(oic, buyer, oic.orders["first"], s.PAID, timeout=40)
    assert s.order_status(oic, buyer, oic.orders["second"]) == s.CANCELLED
