"""Browser-beacon and streaming steps for the PDP (ui-phase-product-detail).

The browser batches tracking beacons to `${gateway}/api/track` as a JSON array of
`{type, listingId, placementId, position, ...}` (see packages/web/analytics/src).
`_record_beacons` taps those requests so steps can assert what the page really sent.
"""

from __future__ import annotations

import json

from playwright.sync_api import expect
from pytest_bdd import when

from src.constants import PageName, timeouts
from src.pages import ListingDetailPage
from tests.e2e.support.world import World

_FLUSH_WAIT_S = 4  # the beacon queue flushes on a short timer


def _detail(world: World) -> ListingDetailPage:
    return world.get_page(PageName.LISTING_DETAIL)  # type: ignore[return-value]


# The browser queue flushes with `navigator.sendBeacon(url, Blob)`; Playwright does not expose a
# Blob body on `request.post_data`, so the beacon is also tapped where it is sent.
_BEACON_TAP = """
(() => {
  const original = navigator.sendBeacon.bind(navigator);
  navigator.sendBeacon = (url, data) => {
    try {
      if (String(url).includes("/api/track") && window.__e2eRecordBeacon) {
        Promise.resolve(data && data.text ? data.text() : String(data))
          .then((text) => window.__e2eRecordBeacon(text))
          .catch(() => {});
      }
    } catch (e) {}
    return original(url, data);
  };
})();
"""


def _record_beacons(world: World) -> list[dict]:
    beacons: list[dict] = []
    seen: set[str] = set()
    world.state.extra["beacons"] = beacons

    def collect(body: str | None) -> None:
        if not body or body in seen:
            return
        try:
            payload = json.loads(body)
        except ValueError:
            return
        seen.add(body)
        beacons.extend(payload if isinstance(payload, list) else [payload])

    def on_request(request) -> None:  # noqa: ANN001
        # fetch() fallback of the queue: the body is visible on the request itself.
        if "/api/track" in request.url:
            collect(request.post_data)

    world.page.on("request", on_request)
    world.page.expose_function("__e2eRecordBeacon", collect)
    world.page.add_init_script(_BEACON_TAP)
    return beacons


def _open_listing_recording(world: World) -> None:
    listing = world.state.listing
    assert listing and listing.listing_id, "No seeded listing in state"
    _record_beacons(world)
    world.navigate_to(PageName.LISTING_DETAIL, listing_id=listing.listing_id)
    expect(_detail(world).add_to_cart_button).to_be_visible(timeout=timeouts.NAVIGATION)


@when("the buyer opens the seeded listing while recording tracking beacons")
def open_seeded_listing_recording(world: World) -> None:
    _open_listing_recording(world)


# ── Tracking ─────────────────────────────────────────────────────────────
