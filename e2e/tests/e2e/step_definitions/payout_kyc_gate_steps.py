"""Payouts require a VERIFIED seller (change payment-payout-kyc-gate).

Built on the payment-ledger steps (`plp_steps`: actors, aged credits, payout calls, generic call
assertions) and the payout-scope steps. Verification state is driven only through the real KYC
RPCs (`flows.kyc_flow`); the scenario owns it, so automatic verification of the shared payout
helpers is switched off (`manual_kyc`).
"""

from __future__ import annotations

from pathlib import Path

from pytest_bdd import given

from tests.e2e.flows import kyc_flow as k
from tests.e2e.step_definitions.pear_authz_payout_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import _seller

REFUSAL = "seller verification required"
SEED_SCRIPT = Path(__file__).resolve().parents[4] / "tools/seed/seed-marketplace.sh"


def _manual(plp) -> None:
    plp.data["manual_kyc"] = True


# ── verification state of the scenario's seller ──────────────────────────
@given("the seller is verified through the KYC RPCs")
def seller_verified(plp):
    _manual(plp)
    k.verify_seller(_seller(plp).token)
