"""Steps for engagement/dispute_stale_update.feature and engagement/dispute_user_erasure.feature
(change engagement-side-integrity).

Black box through the gateway with real users (support/dde_support.py). The only broker access is
the DisputeResolved scan on engagement.events and the UserErased producer.
"""

from __future__ import annotations

from collections import Counter
from concurrent.futures import ThreadPoolExecutor

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import dde_support as d
from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support import oic_order_support as o
from tests.e2e.support.oic_order_support import OicWorld, ok, post

STALE_NOTE = "e2e stale investigating note"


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
        'the buyer filed dispute "{name}" on a plain order and the admin moved it to "{status}"'
    )
)
def dint_plain_investigating(oic: OicWorld, name: str, status: str) -> None:
    order_id = d.plain_order(oic, f"order-{name}")
    _file(oic, name, order_id, "e2e dispute integrity", [])
    ok(d.resolve(oic, d.admin(oic), _did(oic, name), f"DISPUTE_STATUS_{status}"))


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


@when(
    parsers.parse(
        'the admin resolves dispute "{name}" with ruling "{ruling}" while {n:d} stale INVESTIGATING note updates are sent'
    )
)
def dint_race(oic: OicWorld, name: str, ruling: str, n: int) -> None:
    admin = d.admin(oic)
    dispute_id = _did(oic, name)

    def stale() -> str:
        body = {
            "disputeId": dispute_id,
            "status": d.INVESTIGATING,
            "resolution": STALE_NOTE,
        }
        resp = post(oic, admin, d.ENGAGEMENT, "ResolveDispute", body)
        if resp.status_code == 200:
            return "ok"
        return f"{o.code_of(resp)}: {resp.json().get('message', '')}"

    def resolve() -> int:
        return d.resolve(oic, admin, dispute_id, d.RESOLVED, f"DISPUTE_RULING_{ruling}").status_code

    with ThreadPoolExecutor(max_workers=n + 1) as pool:
        futures = [pool.submit(stale) for _ in range(n // 2)]
        resolving = pool.submit(resolve)
        futures += [pool.submit(stale) for _ in range(n - n // 2)]
        assert resolving.result() == 200
        outcomes = Counter(f.result() for f in futures)
    print(f"stale update outcomes: {dict(outcomes)}")


@when(parsers.parse("a UserErased event for the dispute buyer is consumed by engagement"))
def dint_erase(oic: OicWorld) -> None:
    ev.publish_user_erased(oic.actors["buyer"].user_id)
    ev.wait_group_caught_up(ev.ENGAGEMENT_GROUP)


@when(parsers.parse('the admin resolves dispute "{name}" after the erasure'))
def dint_resolve_after(oic: OicWorld, name: str) -> None:
    ok(d.resolve(oic, d.admin(oic), _did(oic, name), d.RESOLVED))


@then(
    parsers.parse(
        'dispute "{name}" is read as "{status}" with a resolution that is not the stale note'
    )
)
def dint_not_reopened(oic: OicWorld, name: str, status: str) -> None:
    got = _read(oic, name)
    assert got.get("status") == f"DISPUTE_STATUS_{status}", got
    assert got.get("ruling") == d.BUYER_FAVOUR, got
    assert got.get("resolution") != STALE_NOTE, got


@then(parsers.parse('dispute "{name}" has exactly {n:d} DisputeResolved facts'))
def dint_facts(oic: OicWorld, name: str, n: int) -> None:
    facts = d.wait_resolved_fact(_did(oic, name)) if n else d.resolved_facts(_did(oic, name))
    assert len(facts) == n, f"{len(facts)} DisputeResolved facts for {name}, wanted {n}"


@then(
    parsers.parse(
        'a later INVESTIGATING note update of dispute "{name}" is refused with code "{code}"'
    )
)
def dint_later_update(oic: OicWorld, name: str, code: str) -> None:
    resp = d.resolve(oic, d.admin(oic), _did(oic, name), d.INVESTIGATING)
    assert o.code_of(resp) == code, resp.text[:300]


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
