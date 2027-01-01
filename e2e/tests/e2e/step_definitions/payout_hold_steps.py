"""Payout hold (change payout-after-returns): from the sale to the payout, through the gateway."""

from __future__ import annotations

import uuid

from pytest_bdd import parsers, then, when

from tests.e2e.step_definitions.payout_kyc_gate_steps import *  # noqa: F401,F403
from tests.e2e.support import plp_support as p
from tests.e2e.support.oic_order_support import post


@when(parsers.parse("the seller asks for a payout of {amount:d}"))
def asks_for_payout(plp, amount):
    seller = plp.actors["seller"]
    plp.responses["last"] = post(
        plp,
        seller,
        p.PAYMENT,
        "RequestPayout",
        {
            "idempotencyKey": uuid.uuid4().hex,
            "amount": amount,
            "bankCode": "VCB",
            "accountNumber": "0123456789",
            "accountName": "NGUYEN VAN BAN",
        },
    )


@then("the payout is refused because the money is held")
def refused_as_held(plp):
    resp = plp.responses["last"]
    assert p.code_of(resp) == "failed_precondition", p.describe(resp)
    assert p.message_of(resp) == "amount is held while its orders can be returned", p.describe(resp)
    assert p.payout_history(plp, plp.actors["seller"]) == []


@when(
    parsers.parse(
        'the order of "{listing}" is shipped, delivered and completed and its return window ends'
    )
)
def order_is_released(plp, listing):
    window = p.require_return_wait()
    seller = plp.actors["seller"]
    order_id = next(e["order"] for e in plp.data["paid"] if e["listing"] == listing)
    before = p.held(plp, seller)
    p.ship_and_complete(plp, seller, plp.actors["b1"], order_id)
    p.wait_released(plp, seller, before, window + p.SETTLE_WAIT_S)


@then("the payout is accepted")
def accepted(plp):
    p.ok(plp.responses["last"])
    history = p.payout_history(plp, plp.actors["seller"])
    assert [int(x["amount"]) for x in history] == [100000], history
