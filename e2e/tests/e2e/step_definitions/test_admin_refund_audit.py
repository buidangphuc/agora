# ruff: noqa: F811
"""Binds payment/admin_refund_audit.feature (payment-admin-refund-audit).

Refund, payment-read and call-result steps are reused from plp_steps / prm_pay_steps. Audit
assertions use support/audit_support.py (import only); that helper takes the browser World, so a
minimal stand-in carries the two things it touches.
"""

from __future__ import annotations

from types import SimpleNamespace

import pytest
from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.step_definitions.plp_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.plp_steps import _actor, _paid, plp  # noqa: F401
from tests.e2e.step_definitions.prm_pay_steps import *  # noqa: F401,F403
from tests.e2e.support import audit_support as audit
from tests.e2e.support import plp_support as p
from tests.e2e.support.oic_order_support import AUTH, login_admin, post

scenarios("payment/admin_refund_audit.feature")

TARGET_TYPE = "payment"
ACTION = "payment.admin_refund"


class _Auth:
    def __init__(self, w):
        self._w = w

    def login(self, username: str, password: str) -> str:
        resp = post(self._w, None, AUTH, "Login", {"identifier": username, "password": password})
        return (resp.json().get("result") or {}).get("token", "")


class _AuditWorld:
    """Duck-typed stand-in for support.world.World: service_factory.auth, state.extra."""

    def __init__(self, w):
        self.service_factory = SimpleNamespace(auth=_Auth(w))
        self.state = SimpleNamespace(extra={})


@pytest.fixture
def aw(plp):
    return _AuditWorld(plp)


@given("a logged-in admin")
def logged_in_admin(plp):
    login_admin(plp)


@then(
    parsers.parse(
        "exactly one payment.admin_refund audit event exists for the payment with the admin as "
        'actor and metadata amount "{amount}" and the order id'
    )
)
def one_audit_event(plp, aw, amount):
    paid = _paid(plp)
    audit.assert_one_event(
        aw,
        target_type=TARGET_TYPE,
        target_id=paid["tx"],
        action=ACTION,
        actor_id=plp.actors["admin"].user_id,
        metadata={"order_id": paid["order"], "amount": amount},
    )


# ── payment-refund-audit-id ──────────────────────────────────────────────
def _rid(plp, label: str) -> str:
    """Per-run unique refund id for a label; the same label always maps to the same id in a scenario."""
    ids = plp.data.setdefault("labelled_refund_ids", {})
    if label not in ids:
        ids[label] = f"{label}-{p.new_refund_id()[-8:]}"[:64]
    return ids[label]


@when(parsers.parse('the admin refunds {amount:d} of the payment with refund id "{label}"'))
def admin_refunds_with_id(plp, amount, label):
    plp.responses["last"] = p.refund(
        plp, plp.actors["admin"], _paid(plp)["tx"], amount, refund_id=_rid(plp, label)
    )


@then(
    parsers.parse(
        "exactly one payment.admin_refund audit event exists for the payment with metadata "
        'refund id "{label}" and amount "{amount}"'
    )
)
def one_audit_event_with_refund_id(plp, aw, label, amount):
    paid = _paid(plp)
    audit.assert_one_event(
        aw,
        target_type=TARGET_TYPE,
        target_id=paid["tx"],
        action=ACTION,
        actor_id=plp.actors["admin"].user_id,
        metadata={"refund_id": _rid(plp, label), "amount": amount, "order_id": paid["order"]},
    )
