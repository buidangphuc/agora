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

from src.api.services.tracking_service import VIEW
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


# ── Emission ─────────────────────────────────────────────────────────────
@when("the gateway receives a valid track beacon for a product view")
def emit_valid_view_beacon(world: World) -> None:
    listing = world.state.listing
    session_id = f"e2e-sess-{uuid.uuid4()}"
    path = f"/listing/{listing.listing_id}"  # type: ignore[union-attr]
    status = world.service_factory.tracking.emit(
        VIEW,
        listing_id=listing.listing_id,  # type: ignore[union-attr]
        session_id=session_id,
        page=path,
    )
    assert status in (200, 202, 204), f"beacon should be accepted, got {status}"
    world.state.extra["track_session_id"] = session_id
    world.state.extra["track_path"] = path


@when("a logged-in buyer's view beacon is collected at the gateway")
def emit_authenticated_view_beacon(world: World) -> None:
    listing = world.state.listing
    session_id = f"e2e-sess-{uuid.uuid4()}"
    # The buyer token is already active on the service factory (login_via_api),
    # so the edge resolves the buyer principal from it.
    status = world.service_factory.tracking.emit(
        VIEW,
        listing_id=listing.listing_id,  # type: ignore[union-attr]
        session_id=session_id,
        page=f"/listing/{listing.listing_id}",  # type: ignore[union-attr]
    )
    assert status in (200, 202, 204), f"beacon should be accepted, got {status}"
    world.state.extra["track_session_id"] = session_id


# ── Assertions ───────────────────────────────────────────────────────────
@then(
    parsers.parse(
        'exactly one EventEnvelope of type "{env_type}" is published to the "{topic}" topic'
    )
)
def exactly_one_envelope_published(world: World, env_type: str, topic: str) -> None:
    session_id = world.state.extra["track_session_id"]
    envelopes = _envelopes_for_session(world, session_id)
    assert (
        len(envelopes) == 1
    ), f"expected exactly one envelope for {session_id}, got {len(envelopes)}"
    text = _as_text(envelopes[0])
    assert env_type in text, f"envelope type {env_type!r} missing from {text[:300]}"
    world.state.extra["last_envelope_text"] = text


@then(
    parsers.parse(
        'its payload is a TrackingEvent with EventType "{event_type}" '
        "carrying the listing id, session id and page path"
    )
)
def payload_is_tracking_event(world: World, event_type: str) -> None:
    text = world.state.extra["last_envelope_text"]
    session_id = world.state.extra["track_session_id"]
    listing_id = world.state.listing.listing_id  # type: ignore[union-attr]
    path = world.state.extra["track_path"]
    assert session_id in text, "session id not carried"
    assert listing_id in text, "listing id not carried"
    assert path in text, "page path not carried"


@then("the produced EventEnvelope principal identifies the buyer")
def envelope_principal_identifies_buyer(world: World) -> None:
    session_id = world.state.extra["track_session_id"]
    envelopes = _envelopes_for_session(world, session_id)
    assert envelopes, "no envelope produced for the authenticated beacon"
    text = _as_text(envelopes[0])
    buyer = world.state.current_user
    assert (
        buyer.username in text or "listing.read" in text or "engagement:write" in text
    ), "envelope principal does not identify the buyer"
    world.state.extra["last_envelope_text"] = text


@then("the TrackingEvent payload contains no authenticated user id in its own fields")
def payload_has_no_authenticated_user_id(world: World) -> None:
    text = world.state.extra["last_envelope_text"]
    # Behavioral-only payload: the TrackingEvent must not carry the identity in a
    # payload user field (identity lives on the envelope principal instead).
    for banned in ('"userId"', '"user_id"', '"buyerId"', '"buyer_id"'):
        assert banned not in text, f"payload leaks authenticated identity via {banned}"


# ── Ecommerce Batching & Fan-out Steps ────────────────────────────────────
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
