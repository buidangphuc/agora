"""Steps for engagement/dispute_user_erasure.feature (change engagement-side-integrity).

Black box through the gateway with real users (support/dde_support.py). The only broker access is
the DisputeResolved scan on engagement.events and the UserErased producer.
"""

from __future__ import annotations

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import dde_support as d
from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support.oic_order_support import OicWorld, ok, post


def _disputes(w: OicWorld) -> dict:
    return w.data.setdefault("dint", {})


def _did(w: OicWorld, name: str) -> str:
    return _disputes(w)[name]


def _read(w: OicWorld, name: str) -> dict:
    return d.get_dispute(w, d.admin(w), _did(w, name))


def _file(
    w: OicWorld, name: str, order_id: str, reason: str, evidence: list[str], return_id: str = ""
) -> None:
    body = {
        "orderId": order_id,
        "defendantId": d.order_seller_id(w, order_id),
        "reason": reason,
        "evidenceUrls": evidence,
    }
    if return_id:
        body["returnId"] = return_id
    got = ok(post(w, w.actors["buyer"], d.ENGAGEMENT, "CreateDispute", body))
    _disputes(w)[name] = got["dispute"]["id"]


@given("a dispute seller and buyer exist")
def dint_parties(oic: OicWorld) -> None:
    d.parties(oic)
    d.admin(oic)


@given(
    parsers.parse(
        'the buyer filed return-linked dispute "{name}" with reason "{reason}" and {n:d} evidence URLs'
    )
)
def dint_return_linked(oic: OicWorld, name: str, reason: str, n: int) -> None:
    order_id, return_id = d.order_with_return(oic, f"order-{name}", "rejected", f"ret-{name}")
    urls = [f"https://example.test/evidence/{name}-{i}.jpg" for i in range(n)]
    _file(oic, name, order_id, reason, urls, return_id)
    ok(d.resolve(oic, d.admin(oic), _did(oic, name), d.INVESTIGATING))


@given(parsers.parse('the admin resolved dispute "{name}" with ruling "{ruling}"'))
def dint_resolved(oic: OicWorld, name: str, ruling: str) -> None:
    ok(d.resolve(oic, d.admin(oic), _did(oic, name), d.RESOLVED, f"DISPUTE_RULING_{ruling}"))


@when(parsers.parse("a UserErased event for the dispute buyer is consumed by engagement"))
def dint_erase(oic: OicWorld) -> None:
    ev.publish_user_erased(oic.actors["buyer"].user_id)
    ev.wait_group_caught_up(ev.ENGAGEMENT_GROUP)


@then(
    parsers.parse(
        'dispute "{name}" has claimant "{claimant}", an empty reason and no evidence URLs'
    )
)
def dint_anonymised(oic: OicWorld, name: str, claimant: str) -> None:
    got = ev.wait_for(
        lambda: _read(oic, name),
        lambda row: row.get("claimantId") == claimant,
        "the dispute still carries the erased claimant id",
    )
    assert not got.get("reason"), got
    assert not got.get("evidenceUrls"), got


@then(
    parsers.parse(
        'dispute "{name}" still reads status "{status}" with ruling "{ruling}" and the seller as defendant'
    )
)
def dint_kept(oic: OicWorld, name: str, status: str, ruling: str) -> None:
    got = _read(oic, name)
    assert got.get("status") == f"DISPUTE_STATUS_{status}", got
    assert got.get("ruling", d.RULING_UNSPECIFIED) == f"DISPUTE_RULING_{ruling}", got
    assert got.get("defendantId") == oic.actors["seller"].user_id, got
