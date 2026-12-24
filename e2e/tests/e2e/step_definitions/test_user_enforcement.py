"""Binds admin/user_enforcement.feature (change identity-user-enforcement, initiative q6-trust-enforcement).

Black box through the gateway as the seeded admin; helpers in support/user_enforcement_support.
"""

from __future__ import annotations

from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.support import audit_support as aud
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

scenarios("admin/user_enforcement.feature")


def _s(world: World) -> dict:
    return world.state.extra.setdefault("ue", {})


# ── Givens ───────────────────────────────────────────────────────────────
@given(parsers.parse("the seeded admin and a buyer signed in on {n:d} devices"))
def admin_and_buyer(world: World, n: int) -> None:
    s = _s(world)
    s["admin_token"] = ue.admin_token(world)
    s["admin_id"] = ue.user_id_of(s["admin_token"])
    buyer = ue.register_user("buyer", "ue_buyer")
    for _ in range(n - 1):
        buyer.update(ue.login(buyer))
    s["buyer"] = buyer


@given("a signed-in seller")
def signed_in_seller(world: World) -> None:
    s = _s(world)
    s.setdefault("admin_token", ue.admin_token(world))
    s["seller"] = ue.register_user("seller", "ue_seller")


@given("another active buyer")
def other_buyer(world: World) -> None:
    _s(world)["other"] = ue.register_user("buyer", "ue_other")


# ── Whens ────────────────────────────────────────────────────────────────
@when(parsers.parse('the admin bans the buyer with reason code "{reason}"'))
def admin_bans_buyer(world: World, reason: str) -> None:
    s = _s(world)
    s["before"] = ue.active_session_count(s["buyer"]["token"])
    s["resp"] = ue.set_user_status(world, s["buyer"]["id"], "banned", reason)


@when("audit is started again")
def audit_up(world: World) -> None:
    aud.start_audit(world)


# ── Thens ────────────────────────────────────────────────────────────────


@then(
    parsers.parse(
        'audit holds exactly 1 user.set_status event for the buyer by the admin with status "{status}"'
    )
)
def audit_one(world: World, status: str) -> None:
    s = _s(world)
    aud.assert_one_event(
        world,
        target_type="user",
        target_id=s["buyer"]["id"],
        action="user.set_status",
        actor_id=s["admin_id"],
        metadata={"status": status},
    )


@then("the buyer's access token is accepted")
def buyer_token_ok(world: World) -> None:
    resp = ue.call(ue.SESSIONS, {}, _s(world)["buyer"]["token"])
    assert resp.status_code == 200, f"{resp.status_code} {resp.text}"


@then(
    parsers.parse(
        "within {sec:d} seconds the buyer's old access token is rejected as unauthenticated"
    )
)
def token_rejected(world: World, sec: int) -> None:
    tok = _s(world)["buyer"]["token"]
    assert _s(world)["resp"].status_code == 200, f"the ban itself failed: {_s(world)['resp'].text}"
    got = ue.wait_until(lambda: ue.call(ue.SESSIONS, {}, tok).status_code == 401, sec)
    assert got, "the banned user's access token was still accepted after the deadline"


@then("the other active buyer's access token is still accepted")
def other_token_ok(world: World) -> None:
    resp = ue.call(ue.SESSIONS, {}, _s(world)["other"]["token"])
    assert resp.status_code == 200, f"{resp.status_code} {resp.text}"
