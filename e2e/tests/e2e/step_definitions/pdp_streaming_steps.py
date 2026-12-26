"""Browser-beacon tap for the PDP (ui-phase-product-detail).

The browser batches tracking beacons to `${gateway}/api/track` as a JSON array of
`{type, listingId, placementId, position, ...}` (see packages/web/analytics/src).
`_record_beacons` taps those requests so steps can assert what the page really sent.
"""

from __future__ import annotations

import json

from tests.e2e.support.world import World

_FLUSH_WAIT_S = 4  # the beacon queue flushes on a short timer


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
