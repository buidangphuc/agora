"""Steps for the seller fee gateway scenario (payment-seller-fee-charge).

Built on the payment-ledger steps (`plp_steps`): seller/buyer actors and the credited order.
"""

from __future__ import annotations

from pytest_bdd import then

from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import _seller
from tests.e2e.support import plp_support as p


def _snapshot(plp) -> list[tuple[str, str, str]]:
    return sorted(
        (e.get("id", ""), e.get("type", ""), str(e.get("amount", "")))
        for e in p.ledger(plp, _seller(plp))
    )


@then("the seller's ledger has no SUBSCRIPTION_FEE entry")
def seller_has_no_fee_entry(plp):
    fees = p.rows(plp, _seller(plp), "SUBSCRIPTION_FEE")
    assert not fees, f"a fee was booked through the gateway: {fees}"
