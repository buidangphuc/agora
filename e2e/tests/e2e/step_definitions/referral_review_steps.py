from __future__ import annotations

import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions import referral_reward_steps as rr
from tests.e2e.support import audit_support as aud
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import referral_events_support as rev
from tests.e2e.support.world import World

RETURN_WINDOW_S = 20.0
SWEEP_WAIT_S = 90.0
RELEASE_WAIT_S = 10.0
RESOLVE_ACTION = "referral.reward_resolve"
TARGET = "referral_reward"


def _admin(oic) -> s.Actor:
    return oic.actors.get("admin") or s.login_admin(oic)


def _queue(oic, status: str) -> list[dict]:
    out: list[dict] = []
    cursor = ""
    while True:
        body = s.ok(
            s.post(
                oic,
                _admin(oic),
                rr.REFERRAL,
                "ListHeldRewards",
                {"status": status, "page": {"pageSize": 100, "cursor": cursor}},
            )
        )
        out.extend(body.get("rewards", []))
        cursor = (body.get("page") or {}).get("nextCursor", "")
        if not cursor:
            return out


def _held(oic) -> dict:
    return oic.data["ref_held"]


@given("the seller has a referral code")
def seller_has_code(oic) -> None:
    body = s.ok(s.post(oic, oic.actors[rr.SELLER], rr.REFERRAL, "CreateReferralCode", {}))
    assert body.get("code"), body
    oic.data.setdefault("ref_codes", {})[rr.SELLER] = body["code"]


@when("the return window of that order ends")
def return_window_ends(oic) -> None:
    done = max(oic.data["ref_completed_at"].values())
    time.sleep(max(0.0, done + RETURN_WINDOW_S - time.time()))


@then(parsers.parse('"{name}" lists a HELD reward after the sweep'))
def lists_held(oic, name: str) -> None:
    rows = rr._poll(
        lambda: rr._rewards(oic, name),
        lambda r: len(r) == 1 and rr._status(r[0]) == "HELD",
        SWEEP_WAIT_S,
    )
    assert len(rows) == 1 and rr._status(rows[0]) == "HELD", rows
    assert "signal" not in str(rows[0]).lower(), f"the inviter reads the reason: {rows[0]}"
    oic.data["ref_held"] = rows[0]


@then(parsers.parse('the review queue shows that reward with the signal "{signal}"'))
def queue_shows(oic, signal: str) -> None:
    rows = [
        r for r in _queue(oic, "REFERRAL_REWARD_STATUS_HELD") if r["rewardId"] == _held(oic)["id"]
    ]
    assert len(rows) == 1, rows
    row = rows[0]
    assert row.get("signals") == [f"REFERRAL_HOLD_SIGNAL_{signal}"], row
    assert row["referrerId"] == oic.actors[rr.SELLER].user_id, row
    assert row["refereeId"] == oic.actors["bob"].user_id, row
    assert row["sellerId"] == oic.actors[rr.SELLER].user_id, row


@when(parsers.parse('an admin voids that reward with the note "{note}"'))
def admin_voids(oic, note: str) -> None:
    body = {
        "rewardId": _held(oic)["id"],
        "resolution": "REFERRAL_REWARD_RESOLUTION_VOID",
        "note": note,
    }
    s.ok(s.post(oic, _admin(oic), rr.REFERRAL, "ResolveHeldReward", body))


@then(parsers.parse('no released reward is published for "{name}"'))
def no_release(oic, name: str) -> None:
    tap = rr._tap(oic)
    tap.drain(RELEASE_WAIT_S)
    found = tap.matching(rev.RELEASED, oic.actors[name].user_id)
    assert not found, found


@then(f"audit holds 1 {RESOLVE_ACTION} event for that reward")
def audited(world: World, oic) -> None:
    aud.assert_one_event(
        world,
        target_type=TARGET,
        target_id=_held(oic)["id"],
        action=RESOLVE_ACTION,
        actor_id=_admin(oic).user_id,
        metadata={"resolution": "void"},
    )
