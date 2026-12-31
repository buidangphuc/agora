# ruff: noqa: F811
"""Binds payment/undo_answers.feature (undo-answers)."""

from __future__ import annotations

from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import _paid, _seller, plp  # noqa: F401
from tests.e2e.step_definitions.prm_pay_steps import *  # noqa: F401,F403
from tests.e2e.support import plp_support as p
from tests.e2e.support.oic_order_support import login_admin

scenarios("payment/undo_answers.feature")


@given("a logged-in admin")
def logged_in_admin(plp):
    login_admin(plp)


@when(parsers.parse("the admin gives {amount:d} of the goods back with Agora as the bearer"))
def admin_gives_back(plp, amount):
    plp.data["before_refund"] = p.balance(plp, _seller(plp))
    plp.responses["last"] = p.refund(
        plp, plp.actors["admin"], _paid(plp)["order"], amount, refund_id=p.new_refund_id(), borne_by="UNDO_BEARER_AGORA"
    )


@then("the seller's ledger shows the refund deduction and Agora's compensation for it")
def deduction_and_compensation(plp):
    deducted = p.wait_rows(plp, _seller(plp), p.DEDUCTION, -200_000, 1)
    paid = [e for e in p.rows(plp, _seller(plp), "COMPENSATION") if e.get("referenceId") == deducted[0].get("referenceId")]
    assert len(paid) == 1 and int(paid[0]["amount"]) > 0, p.ledger(plp, _seller(plp))


@then("the seller's balance is what it was before the refund")
def balance_unchanged(plp):
    p.wait_balance(plp, _seller(plp), plp.data["before_refund"])
