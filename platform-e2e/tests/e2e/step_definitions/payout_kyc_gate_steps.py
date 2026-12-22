"""Payouts require a VERIFIED seller (change payment-payout-kyc-gate).

Built on the payment-ledger steps (`plp_steps`: actors, aged credits, payout calls, generic call
assertions) and the payout-scope steps. Verification state is driven only through the real KYC
RPCs (`flows.kyc_flow`); the scenario owns it, so automatic verification of the shared payout
helpers is switched off (`manual_kyc`). team-verification is stopped and started with docker.
"""

from __future__ import annotations

from pathlib import Path

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.flows import kyc_flow as k
from tests.e2e.step_definitions.pear_authz_payout_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import _seller, any_step
from tests.e2e.support import plp_stack as stack
from tests.e2e.support import plp_support as p

REFUSAL = "seller verification required"
SEED_SCRIPT = Path(__file__).resolve().parents[4] / "platform-core/tools/seed-marketplace.sh"


def _manual(plp) -> None:
    plp.data["manual_kyc"] = True


@pytest.fixture
def kyc_gate_cleanup(plp):
    yield
    if plp.data.pop("verification_stopped", None):
        stack.docker("start", stack.container_name("team-verification"), check=False)
        stack.wait_settled("team-verification")


# ── verification state of the scenario's seller ──────────────────────────
@given("the seller is verified through the KYC RPCs")
def seller_verified(plp):
    _manual(plp)
    k.verify_seller(_seller(plp).token)


@given("the seller has never submitted verification")
def seller_never_submitted(plp):
    _manual(plp)
    assert k.status_of(_seller(plp).token) == k.NOT_SUBMITTED


# ── team-verification outage ─────────────────────────────────────────────
@any_step("team-verification is stopped")
def verification_stopped(plp, kyc_gate_cleanup):
    stack.docker("stop", stack.container_name("team-verification"))
    plp.data["verification_stopped"] = True


# ── payout assertions ────────────────────────────────────────────────────
@then(parsers.parse("the seller's payout history lists a payout of {amount:d}"))
def history_lists_payout(plp, amount):
    history = p.payout_history(plp, _seller(plp))
    assert any(int(x.get("amount", 0)) == amount for x in history), history


@then(parsers.parse("the seller's ledger has exactly {n:d} PAYOUT entry"))
def ledger_has_n_payouts(plp, n):
    entries = p.rows(plp, _seller(plp), p.PAYOUT)
    assert len(entries) == n, entries


# ── authorization before the gate ────────────────────────────────────────
@then(parsers.parse("the seller's verification status is {status}"))
def seller_status_is(plp, status):
    assert k.status_of(_seller(plp).token) == f"VERIFICATION_STATUS_{status}"


# ── configuration ────────────────────────────────────────────────────────
@when("team-payment is started with UPSTREAM_VERIFICATION_ADDR unset and then blank")
def start_without_address(plp):
    plp.data["startups"] = [
        (mode, *stack.run_payment_with_env(env))
        for mode, env in (("unset", {}), ("blank", {"UPSTREAM_VERIFICATION_ADDR": ""}))
    ]


@then(parsers.parse('each container exits non-zero and its log names "{key}"'))
def startup_refused_naming(plp, key):
    problems = []
    for mode, code, logs in plp.data["startups"]:
        if code is None:
            problems.append(f"{mode}: still running after the timeout (no startup error)")
        elif code == 0:
            problems.append(f"{mode}: exited 0")
        elif key not in logs:
            problems.append(f"{mode}: exit {code} but the log does not name {key}: {logs[-300:]!r}")
    assert not problems, "; ".join(problems)


# ── seeded demo seller ───────────────────────────────────────────────────
