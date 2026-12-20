"""Steps for referral/referral_user_erasure_pending.feature (change engagement-side-integrity).

Reuses the referral reward world (referral_reward_steps) and the commerce erasure givens; the
observations are ListReferralRewards and the referral order DLQ on the broker.
"""

from __future__ import annotations

import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions import referral_reward_steps as rr
from tests.e2e.support import erasure_events_support as ev

ORDER_DLQ = "referral.order.dlq"


def _rep(oic) -> dict:
    return oic.data.setdefault("refpend", {})


@given(parsers.parse('the only reward of "{name}" is PENDING'))
def rep_pending(oic, name: str) -> None:
    rows = rr._rewards(oic, name)
    assert len(rows) == 1 and rr._status(rows[0]) == "PENDING", (
        f"control: the reward must be PENDING before the erasure (the stack releases too fast?): {rows}"
    )
    _rep(oic)["before"] = rows[0]


@then(parsers.parse('the reward of "{name}" is VOID with the same id and amount'))
def rep_void(oic, name: str) -> None:
    before = _rep(oic)["before"]
    rows = ev.wait_for(
        lambda: rr._rewards(oic, name),
        lambda r: len(r) == 1 and rr._status(r[0]) == "VOID",
        "the pending reward of the erased referrer did not become VOID",
    )
    assert rows[0]["id"] == before["id"] and rows[0]["amount"] == before["amount"], rows


@when("the referral order events were consumed")
def rep_consumed(oic) -> None:
    time.sleep(rr.CONSUME_SETTLE_S)


@then(parsers.parse('the rewards of "{name}" are still exactly that one VOID reward'))
def rep_unchanged(oic, name: str) -> None:
    rows = rr._rewards(oic, name)
    before = _rep(oic)["before"]
    assert [(r["id"], rr._status(r), r["amount"]) for r in rows] == [
        (before["id"], "VOID", before["amount"])
    ], rows


@then(parsers.parse('no record of the later order of "{name}" reached the referral order DLQ'))
def rep_no_dlq(oic, name: str) -> None:
    order_id = oic.data["ref_orders"][name][-1]
    ev.assert_dlq_empty(ORDER_DLQ, order_id.encode())
