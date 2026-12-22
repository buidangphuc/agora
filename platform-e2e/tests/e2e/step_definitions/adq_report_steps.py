"""Tracking quality report through the gateway (analytics-data-quality, area adq-e2e)."""

from __future__ import annotations

from datetime import UTC, datetime, timedelta

from pytest_bdd import given, then, when

from tests.e2e.support import adq_support as adq
from tests.e2e.support import tii_support as tii
from tests.e2e.support.world import World

FRESH_WITHIN = timedelta(minutes=5)


def _x(world: World) -> dict:
    return world.state.extra


# ── Givens ───────────────────────────────────────────────────────────────
@given("the seeded admin")
def seeded_admin(world: World) -> None:
    _x(world)["adq_admin"] = adq.admin_token(world)


# ── Duplicates ───────────────────────────────────────────────────────────
# ── Fresh views ──────────────────────────────────────────────────────────
@when("a visitor posts three views of a listing and the admin reads the report for the last hour")
def post_three_views_and_read(world: World) -> None:
    x = _x(world)
    listing = f"e2e-adq-{tii.run_id()}"
    # Wait for THESE views, not just any three: older views already satisfy ">= 3", and a
    # freshly (re)started sink may not have written anything new yet.
    before = adq.count(
        adq.type_row(adq.poll_report(x["adq_admin"], lambda r: True), "view"), "events"
    )
    adq.post_views(3, listingId=listing)
    x["adq_report"] = adq.poll_report(
        x["adq_admin"],
        lambda r: adq.count(adq.type_row(r, "view"), "events") >= before + 3 and _fresh(r),
    )


def _fresh(report: dict) -> bool:
    raw = report.get("lastIngestedAt")
    if not raw:
        return False
    age = datetime.now(UTC) - datetime.fromisoformat(raw.replace("Z", "+00:00"))
    return timedelta(seconds=-60) <= age <= FRESH_WITHIN


@then(
    "the view count is at least 3, the latest ingest time is within the last 5 minutes, "
    "and the status is not degraded for stale"
)
def fresh_views_report(world: World) -> None:
    report = _x(world)["adq_report"]
    assert adq.count(adq.type_row(report, "view"), "events") >= 3, report
    last = datetime.fromisoformat(report["lastIngestedAt"].replace("Z", "+00:00"))
    age = datetime.now(UTC) - last
    assert timedelta(seconds=-60) <= age <= FRESH_WITHIN, f"last ingest {age} ago: {report}"
    assert "stale" not in report.get("reasons", []), report


# ── Missing listing ──────────────────────────────────────────────────────
# ── Window out of range ──────────────────────────────────────────────────
@then("the call fails with invalid_argument")
def invalid_argument(world: World) -> None:
    resp = _x(world)["adq_resp"]
    assert resp.status_code == 400, f"expected 400, got {resp.status_code} {resp.text[:300]}"
    assert resp.json().get("code") == "invalid_argument", resp.text[:300]


# ── Access ───────────────────────────────────────────────────────────────
