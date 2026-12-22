"""Payouts require the seller scope (port-edge-authz-residuals / payment-access-control).

Built on the payment-ledger steps (`plp_steps`): its seller/buyer actors, the aged-credit
precondition and the generic call assertions. Only what the scope scenarios add lives here.
"""

from __future__ import annotations

from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403

# RequestWalletPayout books a PAYOUT ledger entry; ListPayoutHistory lists only the
# bank-detail RequestPayout payouts, so the wallet ledger is the record to check.
