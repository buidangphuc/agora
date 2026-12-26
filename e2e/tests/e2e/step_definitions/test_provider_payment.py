# ruff: noqa: F811
"""Binds payment/provider_payment.feature (change payment-provider-flow)."""

from __future__ import annotations

from pytest_bdd import given, scenarios, then, when

from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401  (fixture)
from tests.e2e.support import oic_order_support as s

scenarios("payment/provider_payment.feature")


def _complete(oic, outcome: str) -> None:
    s.ok(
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


@then("both provider orders become paid")
def then_both_paid(oic):
    for key in ("first", "second"):
        s.wait_status(oic, oic.actors["buyer"], oic.orders[key], s.PAID, timeout=40)


@then("the first provider order becomes paid and the second stays cancelled")
def then_one_paid(oic):
    buyer = oic.actors["buyer"]
    s.wait_status(oic, buyer, oic.orders["first"], s.PAID, timeout=40)
    assert s.order_status(oic, buyer, oic.orders["second"]) == s.CANCELLED
