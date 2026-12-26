"""Tracking step definitions: beacons at the gateway edge (`POST /api/track`), read back in the reports."""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import PageName, timeouts
from tests.e2e.support import audit_support as aud
from tests.e2e.support import roe_support as roe
from tests.e2e.support.world import World


@when(
    parsers.parse(
        'the gateway receives an impression and a click beacon with placement "{placement}" for the listing'
    )
)
def emit_impression_and_click_with_placement(world: World, placement: str) -> None:
    listing = world.state.listing
    beacon = {
        "listing_id": listing.listing_id,  # type: ignore[union-attr]
        "anonymous_id": roe.unique("anon"),
        "impression_id": roe.unique("imp"),
        "placement_id": placement,
        "model_version": roe.unique("model"),
    }
    # A click counts only on an impression that was served before it.
    for kind in ("impression", "click"):
        roe.post([roe.beacon(kind, **beacon)], world.state.current_user.token)
    world.state.extra["track_model"] = beacon["model_version"]


@then(
    parsers.parse(
        'the recommendation report counts the impression and the click under placement "{placement}"'
    )
)
def report_counts_both(world: World, placement: str) -> None:
    model = world.state.extra["track_model"]

    def counted(report: dict) -> bool:
        row = roe.row(report, placement, model)
        return roe.num(row, "impressions") == 1 and roe.num(row, "clicks") == 1

    roe.poll_report(aud.admin_token(world), counted)


@then("the seller analytics funnel counts the impression")
def seller_funnel_counts_impression(world: World) -> None:
    # The seeded seller owns the listing; the Analysis page reads the same
    # getSellerFunnel the beacons feed (eventually consistent, so poll by reload).
    from tests.e2e.flows import login_via_api

    seller = world.state.seeded_seller
    assert seller, "listing seed must have created a seller"
    login_via_api(world, seller)
    analytics = world.navigate_to(PageName.SELLER_ANALYTICS)
    # The "Lượt hiển thị" Statistic cell shows the funnel impressions.
    cell = analytics.kpi_row.locator("div", has_text="Lượt hiển thị").first  # type: ignore[attr-defined]
    for _ in range(6):
        try:
            expect(cell).to_have_text(
                re.compile(r"Lượt hiển thị\s*[1-9]"), timeout=timeouts.DEFAULT
            )
            return
        except AssertionError:
            world.page.reload(wait_until="domcontentloaded")
    raise AssertionError("seller funnel never counted the impression")
