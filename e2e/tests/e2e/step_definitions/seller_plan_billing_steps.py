"""Steps for promotion-plan-billing: the plan fee in the seller's wallet ledger.

Built on the payment-ledger steps (`plp_steps`) for the funded seller.
"""

from __future__ import annotations

from pytest_bdd import parsers, then

from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import _seller
from tests.e2e.support import plp_support as p
from tests.e2e.support.oic_order_support import Actor


def _fees(w, actor: Actor) -> list[dict]:
    return p.rows(w, actor, "SUBSCRIPTION_FEE")


@then(parsers.parse("the seller's ledger holds exactly one SUBSCRIPTION_FEE of {amount:d}"))
def one_fee(plp, amount):
    fees = _fees(plp, _seller(plp))
    assert len(fees) == 1, f"expected one SUBSCRIPTION_FEE, got {fees}"
    assert int(fees[0]["amount"]) == amount, fees[0]
