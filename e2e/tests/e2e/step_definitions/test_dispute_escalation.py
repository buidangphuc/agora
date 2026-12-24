"""Binds engagement/dispute_escalation.feature (change engagement-dispute-escalation, q6-trust-enforcement).

Black box through the gateway with real, distinct users. The audit trail is read with QueryAuditLog
as admin.
"""

from __future__ import annotations

import pytest
from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.support import dde_support as d
from tests.e2e.support.oic_order_support import OicWorld, code_of

scenarios("engagement/dispute_escalation.feature")


def _did(w: OicWorld, name: str) -> str:
    return w.data["disputes"][name]


@pytest.fixture
def dde():
    w = OicWorld()
    w.data.update(returns={}, disputes={})
    return w


@given("a seller and a buyer exist")
def seller_and_buyer(dde: OicWorld) -> None:
    d.parties(dde)


@given(parsers.parse('the buyer has order "{order}" with an "{state}" return "{ret}"'))
@given(parsers.parse('the buyer has order "{order}" with a "{state}" return "{ret}"'))
def order_with_return(dde: OicWorld, order: str, state: str, ret: str) -> None:
    d.order_with_return(dde, order, state, ret)


@when(parsers.parse('the buyer escalates return "{ret}" of order "{order}" as dispute "{name}"'))
def escalate_named(dde: OicWorld, ret: str, order: str, name: str) -> None:
    order_id = dde.orders[order]
    resp = d.create_dispute(
        dde,
        dde.actors["buyer"],
        order_id,
        d.order_seller_id(dde, order_id),
        dde.data["returns"][ret],
    )
    dde.responses["call"] = resp
    if resp.status_code == 200:
        dde.data["disputes"][name] = resp.json()["dispute"]["id"]


@when(parsers.parse('the buyer escalates return "{ret}" of order "{order}"'))
def escalate(dde: OicWorld, ret: str, order: str) -> None:
    order_id = dde.orders[order]
    dde.responses["call"] = d.create_dispute(
        dde,
        dde.actors["buyer"],
        order_id,
        d.order_seller_id(dde, order_id),
        dde.data["returns"][ret],
    )


@when(parsers.parse('the admin moves dispute "{name}" to "{status}"'))
def admin_moves(dde: OicWorld, name: str, status: str) -> None:
    dde.responses["call"] = d.resolve(
        dde, d.admin(dde), _did(dde, name), f"DISPUTE_STATUS_{status}"
    )


@when(parsers.parse('the buyer moves dispute "{name}" to "{status}" with ruling "{ruling}"'))
def buyer_moves(dde: OicWorld, name: str, status: str, ruling: str) -> None:
    dde.responses["call"] = d.resolve(
        dde,
        dde.actors["buyer"],
        _did(dde, name),
        f"DISPUTE_STATUS_{status}",
        f"DISPUTE_RULING_{ruling}",
    )


@then("the dispute call succeeds")
def call_succeeds(dde: OicWorld) -> None:
    resp = dde.responses["call"]
    assert resp.status_code == 200, f"expected 200, got {resp.status_code}: {resp.text[:400]}"


@then(parsers.parse('the dispute call is refused with code "{code}"'))
def call_refused(dde: OicWorld, code: str) -> None:
    resp = dde.responses["call"]
    assert resp.status_code != 200, f"expected {code}, got 200: {resp.text[:400]}"
    assert code_of(resp) == code, f"expected {code}, got {resp.status_code}: {resp.text[:400]}"


@then(
    parsers.parse(
        'the dispute call succeeds with dispute "{name}" OPEN and linked to return "{ret}"'
    )
)
def created_linked(dde: OicWorld, name: str, ret: str) -> None:
    resp = dde.responses["call"]
    assert resp.status_code == 200, f"expected 200, got {resp.status_code}: {resp.text[:400]}"
    dispute = resp.json()["dispute"]
    assert dispute.get("status") == d.OPEN, dispute
    assert dispute.get("returnId") == dde.data["returns"][ret], dispute
    assert dispute.get("id") == _did(dde, name), dispute


@then(parsers.parse('dispute "{name}" reads status "{status}" with ruling "{ruling}"'))
def reads(dde: OicWorld, name: str, status: str, ruling: str) -> None:
    dispute = d.get_dispute(dde, dde.actors["buyer"], _did(dde, name))
    assert (
        dispute.get("status", "DISPUTE_STATUS_UNSPECIFIED") == f"DISPUTE_STATUS_{status}"
    ), dispute
    assert dispute.get("ruling", d.RULING_UNSPECIFIED) == f"DISPUTE_RULING_{ruling}", dispute


@then(parsers.parse('dispute "{name}" has {count:d} dispute.resolve audit events'))
def audit_count(dde: OicWorld, name: str, count: int) -> None:
    got = d.audit_events(dde, _did(dde, name))
    assert len(got) == count, f"want {count} dispute.resolve event(s), got {got}"
