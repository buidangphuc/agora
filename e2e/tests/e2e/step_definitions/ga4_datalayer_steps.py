"""GA4 data layer / batched-beacon steps, shared by the consent, GA4 and referrer features.

Black-box: everything is observed from the browser (window.dataLayer, the DOM, the
network requests to /api/track and googletagmanager.com), never from frontend code.
"""

from __future__ import annotations

import json
import re

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import timeouts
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
    mocked: list[str] = []
    world.state.extra["google_mocked"] = mocked

    def handle(route) -> None:  # noqa: ANN001
        mocked.append(route.request.url)
        if "/collect" in route.request.url or "/g/" in route.request.url:
            route.fulfill(status=204, body="")
        else:
            route.fulfill(status=200, content_type="application/javascript", body=_STUB_GTM)

    world.page.route(_GOOGLE_HOST, handle)


def _start_recording(world: World) -> None:
    _mock_google(world)
    batches: list[list[dict]] = []  # one entry per POST to /api/track
    gtm_requests: list[str] = []
    world.state.extra["track_batches"] = batches
    world.state.extra["gtm_requests"] = gtm_requests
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
        if _GOOGLE_HOST.match(request.url):
            gtm_requests.append(request.url)
        if "/api/track" in request.url:
            collect(request.post_data)

    world.page.on("request", on_request)
    world.page.expose_function("__e2eRecordBatch", collect)
    world.page.add_init_script(_TAP)


@when("the tracking queue idle window elapses")
def idle_window(world: World) -> None:
    world.page.wait_for_timeout(_IDLE_WAIT_MS)


# ── GTM gating ───────────────────────────────────────────────────────────
@then(parsers.parse('exactly {n:d} script element with id "{gtm_id}" in its src is in the DOM'))
def gtm_script_present(world: World, n: int, gtm_id: str) -> None:
    sel = f"script[src*='googletagmanager.com'][src*='id={gtm_id}']"
    expect(world.page.locator(sel)).to_have_count(n, timeout=timeouts.NAVIGATION)


@then("the GTM script was served by the intercepted mock")
def gtm_served_by_mock(world: World) -> None:
    mocked = world.state.extra["google_mocked"]
    assert any("googletagmanager.com/gtm.js" in u for u in mocked), f"gtm.js not mocked: {mocked}"
    expect(world.page.locator("script[src*='googletagmanager.com'][src*='id=GTM-']")).to_have_count(
        1, timeout=timeouts.NAVIGATION
    )


@then("no request reached a real Google host")
def no_real_google_request(world: World) -> None:
    seen = world.state.extra["gtm_requests"]
    mocked = world.state.extra["google_mocked"]
    assert seen, "no Google-host request observed; the mock was never exercised"
    leaked = [u for u in seen if u not in mocked]
    assert not leaked, f"requests not intercepted by the mock: {leaked}"
