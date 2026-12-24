"""Binds security/audit_query_filters.feature (change audit-query-filters, initiative q3-audit-log).

Black box through the gateway; rows are seeded by direct SQL via support/audit_support.
"""

from __future__ import annotations

import pytest
from pytest_bdd import given, scenarios, then, when

from tests.e2e.support import audit_support as aud
from tests.e2e.support.world import World

scenarios("security/audit_query_filters.feature")

PASSWORD = "Sup3r-secret-pass!"
DAY = "2026-01-01T"


def _x(world: World) -> dict:
    return world.state.extra


def _t(world: World, label: str) -> tuple[str, str]:
    return _x(world)["aud_targets"][label]


def _new_target(world: World, label: str) -> tuple[str, str]:
    tt, tid = aud.fresh_target()
    _x(world).setdefault("aud_targets", {})[label] = (tt, tid)
    return tt, tid


def _ts(clock: str) -> str:
    return f"{DAY}{clock}Z"


def _events(resp) -> list[dict]:
    assert resp.status_code == 200, f"{resp.status_code} {resp.text}"
    return resp.json().get("events", [])


def _total(resp) -> int:
    return int((resp.json().get("page") or {}).get("total", 0))


# ── Givens ───────────────────────────────────────────────────────────────
@given("the seeded admin")
def seeded_admin(world: World) -> None:
    _x(world)["aud_admin"] = aud.admin_token(world)




@given('a fresh target "A" with 2 events and a fresh target "B" with 1 event')
def two_targets(world: World) -> None:
    tt_a, id_a = _new_target(world, "A")
    # B shares A's target_type: only target_id tells them apart.
    _, id_b = aud.fresh_target()
    tt_b = tt_a
    _x(world)["aud_targets"]["B"] = (tt_b, id_b)
    ids = aud.seed_events(
        [
            {
                "action": "listing.update",
                "target_type": tt_a,
                "target_id": id_a,
                "created_at": _ts("10:00:00"),
            },
            {
                "action": "listing.update",
                "target_type": tt_a,
                "target_id": id_a,
                "created_at": _ts("11:00:00"),
            },
            {
                "action": "listing.update",
                "target_type": tt_b,
                "target_id": id_b,
                "created_at": _ts("12:00:00"),
            },
        ]
    )
    _x(world)["aud_ids"] = ids


# ── Whens ────────────────────────────────────────────────────────────────


@when("audit is stopped through the helper")
def stop(world: World) -> None:
    aud.stop_audit(world)


@when("audit is started again through the helper")
def start(world: World) -> None:
    aud.start_audit(world)


@when("the scenario teardown runs")
def teardown_now(world: World) -> None:
    world.cleanup()


# ── Thens ────────────────────────────────────────────────────────────────




@then("a later admin QueryAuditLog through the gateway returns HTTP 200")
def later_200(world: World) -> None:
    resp = aud.query_events(_x(world)["aud_admin"], page_size=1)
    assert resp.status_code == 200, f"{resp.status_code} {resp.text}"


@then("stopping audit twice through the helper is harmless")
def stop_twice(world: World) -> None:
    aud.stop_audit(world)
    aud.stop_audit(world)  # idempotent: no docker error
    aud.start_audit(world)
    later_200(world)


@then("the helper query raises AuditUnavailable instead of returning an empty list")
def query_raises(world: World) -> None:
    tt, tid = _t(world, "A")
    with pytest.raises(aud.AuditUnavailable):
        aud.query_events(_x(world)["aud_admin"], target_type=tt, target_id=tid)


@then("the helper events_for raises AuditUnavailable instead of returning an empty list")
def events_for_raises(world: World) -> None:
    tt, tid = _t(world, "A")
    with pytest.raises(aud.AuditUnavailable):
        aud.events_for(world, tt, tid, token=_x(world)["aud_admin"])
