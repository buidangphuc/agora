"""Tracking (analytics beacon -> analytics.events) step definitions.

Emits browsing beacons at the gateway edge (`POST /api/track`) and asserts the
resulting `EventEnvelope` on the `analytics.events` Kafka topic. Kafka assertions
run only against the local stack (broker + `kafka-python`); see tracking_flow.py.
"""

from __future__ import annotations

import re
import uuid

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import PageName, timeouts
from tests.e2e.flows import consume_tracking_events, tracking_event_type
from tests.e2e.support.world import World


def _envelopes_for_session(world: World, session_id: str) -> list:
    return consume_tracking_events(
        world.settings.kafka_brokers,
        world.settings.kafka_analytics_topic,
        contains=session_id,
    )


def _as_text(envelope) -> str:
    import json

    if isinstance(envelope, (bytes, bytearray)):
        return envelope.decode("utf-8", errors="replace")
    return json.dumps(envelope)


# ── Placement attribution regression (ui-phase-seller 7.4) ────────────────
@when(
    parsers.parse(
        'the gateway receives an impression and a click beacon with placement "{placement}" for the listing'
    )
)
def emit_impression_and_click_with_placement(world: World, placement: str) -> None:
    listing = world.state.listing
    session_id = f"e2e-sess-{uuid.uuid4()}"
    impression_id = f"imp-{uuid.uuid4()}"
    common = {
        "listingId": listing.listing_id,  # type: ignore[union-attr]
        "sessionId": session_id,
        "path": "/",
        "position": 1,
        "placementId": placement,
        "impressionId": impression_id,
        "modelVersion": "e2e-v1",
    }
    status = world.service_factory.tracking.emit_batch(
        [{"type": "impression", **common}, {"type": "click", **common}]
    )
    assert status in (200, 202, 204), f"batch beacon should be accepted, got {status}"
    world.state.extra["track_session_id"] = session_id
    world.state.extra["impression_id"] = impression_id


@then(
    parsers.parse(
        'both beacons are published to the "{topic}" topic carrying placement "{placement}"'
    )
)
def both_beacons_carry_placement(world: World, topic: str, placement: str) -> None:
    session_id = world.state.extra["track_session_id"]
    envelopes = _envelopes_for_session(world, session_id)
    kinds = {
        kind: [_as_text(e) for e in envelopes if tracking_event_type(e) == kind]
        for kind in ("EVENT_TYPE_IMPRESSION", "EVENT_TYPE_CLICK")
    }
    for kind, found in kinds.items():
        assert found, f"no {kind} envelope published for session {session_id}"
        assert placement in found[0], f"{kind} lost its placement {placement!r}: {found[0][:300]}"
        assert world.state.extra["impression_id"] in found[0], f"{kind} lost its impression id"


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
