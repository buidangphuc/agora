"""Steps for referral/referral_user_erasure_pending.feature (change engagement-side-integrity).

Reuses the referral reward world (referral_reward_steps) and the commerce erasure givens.
ListReferralRewards omits VOID rewards, so the voided row is read from referral_db.referral_rewards;
the other observations are ListReferralRewards and the referral order DLQ on the broker.
"""

from __future__ import annotations

import subprocess
import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions import referral_reward_steps as rr
from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support import review_order_support as ros

ORDER_DLQ = "referral.order.dlq"


def _rep(oic) -> dict:
    return oic.data.setdefault("refpend", {})


def _stored(oic, name: str) -> list[tuple[str, str, int]]:
    sql = (
        "SELECT id, status, amount FROM referral_rewards WHERE user_id = "
        f"{ros.sql_lit(oic.actors[name].user_id)}"
    )
    res = subprocess.run(
        [
            "docker", "exec", ros.postgres_container(), "psql", "-U", "postgres",
            "-d", "referral_db", "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
        ],
        capture_output=True,
        text=True,
        timeout=90,
    )  # fmt: skip
    assert res.returncode == 0, f"psql failed: {res.stderr.strip()[:400]}"
    rows = (line.split("|") for line in res.stdout.split())
    return [(rid, status, int(amount)) for rid, status, amount in rows]


def _voided(oic) -> list[tuple[str, str, int]]:
    before = _rep(oic)["before"]
    return [(before["id"], "VOID", int(before["amount"]))]


@given(parsers.parse('the only reward of "{name}" is PENDING'))
def rep_pending(oic, name: str) -> None:
    rows = rr._rewards(oic, name)
    assert len(rows) == 1 and rr._status(rows[0]) == "PENDING", (
        f"control: the reward must be PENDING before the erasure (the stack releases too fast?): {rows}"
    )
    _rep(oic)["before"] = rows[0]


@then(parsers.parse('the reward of "{name}" is VOID with the same id and amount'))
def rep_void(oic, name: str) -> None:
    ev.wait_for(
        lambda: _stored(oic, name),
        lambda rows: rows == _voided(oic),
        "the pending reward of the erased referrer did not become VOID",
    )
    assert rr._rewards(oic, name) == []


@when("the referral order events were consumed")
def rep_consumed(oic) -> None:
    time.sleep(rr.CONSUME_SETTLE_S)


@then(parsers.parse('the rewards of "{name}" are still exactly that one VOID reward'))
def rep_unchanged(oic, name: str) -> None:
    assert _stored(oic, name) == _voided(oic)
    assert rr._rewards(oic, name) == []


@then(parsers.parse('no record of the later order of "{name}" reached the referral order DLQ'))
def rep_no_dlq(oic, name: str) -> None:
    order_id = oic.data["ref_orders"][name][-1]
    ev.assert_dlq_empty(ORDER_DLQ, order_id.encode())
