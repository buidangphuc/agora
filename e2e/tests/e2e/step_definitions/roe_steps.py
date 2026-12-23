"""Recommendation performance report through the gateway (recsys-online-evaluation, area roe-e2e)."""

from __future__ import annotations

from pytest_bdd import given, then, when

from tests.e2e.support import adq_support as adq
from tests.e2e.support import roe_support as roe
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return world.state.extra


def _ids(world: World, prefix: str) -> dict:
    """Test-only placement, model version, impression id and anonymous id for this scenario."""
    x = _x(world)
    x["roe"] = {
        "placement": roe.unique(f"placement-{prefix}"),
        "model": roe.unique(f"model-{prefix}"),
        "impression": roe.unique("imp"),
        "anon": roe.unique("anon"),
    }
    return x["roe"]


# ── Givens ───────────────────────────────────────────────────────────────
@given("the seeded admin for recommendation performance")
def seeded_admin(world: World) -> None:
    _x(world)["roe_admin"] = adq.admin_token(world)


# ── Impressions and clicks ───────────────────────────────────────────────
@when(
    "a visitor posts 2 impressions of a recommendation row and 1 click on one of its listings "
    "with the same impressionId"
)
def post_two_impressions_one_click(world: World) -> None:
    i = _ids(world, "ctr")
    listings = [roe.unique("listing"), roe.unique("listing")]
    kw = dict(
        anonymous_id=i["anon"],
        impression_id=i["impression"],
        placement_id=i["placement"],
        model_version=i["model"],
    )
    roe.post(
        [roe.beacon("impression", listing_id=lid, **kw) for lid in listings]
        + [roe.beacon("click", listing_id=listings[0], **kw)]
    )


@then(
    "the admin's report for the last hour has a row for that placement and model with at least "
    "1 impression, at least 2 item impressions and at least 1 click"
)
def row_has_counts(world: World) -> None:
    x = _x(world)
    i = x["roe"]

    def ok(report: dict) -> bool:
        r = roe.row(report, i["placement"], i["model"])
        return (
            roe.num(r, "impressions") >= 1
            and roe.num(r, "itemImpressions") >= 2
            and roe.num(r, "clicks") >= 1
        )

    report = roe.poll_report(x["roe_admin"], ok)
    assert ok(report), report


# ── Attribution ──────────────────────────────────────────────────────────
# ── Fallback share ───────────────────────────────────────────────────────
# ── Access ───────────────────────────────────────────────────────────────
