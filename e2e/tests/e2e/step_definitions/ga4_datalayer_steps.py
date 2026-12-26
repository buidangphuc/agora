"""GA4 data layer / batched-beacon steps, shared by the consent and GA4 features.

Black-box: everything is observed from the browser (window.dataLayer, the DOM, the
network requests to /api/track and googletagmanager.com), never from frontend code.
"""

from __future__ import annotations

import json
import re

from tests.e2e.support.world import World

_IDLE_WAIT_MS = 4_000  # spec: queue flushes after 2 s idle; leave margin

# navigator.sendBeacon bodies are Blobs that Playwright cannot read from the request.
_TAP = """
(() => {
  const original = navigator.sendBeacon.bind(navigator);
  navigator.sendBeacon = (url, data) => {
    try {
      if (String(url).includes("/api/track") && window.__e2eRecordBatch) {
        Promise.resolve(data && data.text ? data.text() : String(data))
          .then((t) => window.__e2eRecordBatch(t)).catch(() => {});
      }
    } catch (e) {}
    return original(url, data);
  };
})();
"""


_GOOGLE_HOST = re.compile(
    r"^https?://([^/]*\.)?(googletagmanager\.com|google-analytics\.com|analytics\.google\.com"
    r"|doubleclick\.net)(:\d+)?(/|$)"
)
_STUB_GTM = "/* e2e stub gtm.js: no-op */\nwindow.dataLayer = window.dataLayer || [];"


def _mock_google(world: World) -> None:
    """GTM/GA4 is mock-only in e2e: fulfil every Google tag/analytics request locally."""

    def handle(route) -> None:  # noqa: ANN001
        if "/collect" in route.request.url or "/g/" in route.request.url:
            route.fulfill(status=204, body="")
        else:
            route.fulfill(status=200, content_type="application/javascript", body=_STUB_GTM)

    world.page.route(_GOOGLE_HOST, handle)


def _start_recording(world: World) -> None:
    _mock_google(world)
    batches: list[list[dict]] = []  # one entry per POST to /api/track
    world.state.extra["track_batches"] = batches
    seen: set[str] = set()

    def collect(body: str | None) -> None:
        if not body or body in seen:
            return
        try:
            payload = json.loads(body)
        except ValueError:
            return
        seen.add(body)
        batches.append(payload if isinstance(payload, list) else [payload])

    def on_request(request) -> None:  # noqa: ANN001
        if "/api/track" in request.url:
            collect(request.post_data)

    world.page.on("request", on_request)
    world.page.expose_function("__e2eRecordBatch", collect)
    world.page.add_init_script(_TAP)
