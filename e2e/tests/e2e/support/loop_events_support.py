"""Helpers for tracking/loop_events.feature (frontend-loop-events).

Black box: the browser is observed through `window.dataLayer`, `document.cookie` and the requests to
`/api/track`, analytics through its retention report. Nothing here reads frontend code.
"""

from __future__ import annotations

import base64
import json
from datetime import UTC, datetime, timedelta

from tests.e2e.support import srm_support as srm

COHORTS = "/platform.analytics.v1.AnalyticsQueryService/GetRetentionCohorts"

AUTH_COOKIE = "agora_auth_evt"

# navigator.sendBeacon bodies are Blobs Playwright cannot read from the request: tap them.
_TAP = """
(() => {
  const original = navigator.sendBeacon.bind(navigator);
  navigator.sendBeacon = (url, data) => {
    try {
      if (String(url).includes("/api/track") && window.__e2eLoopRecord) {
        Promise.resolve(data && data.text ? data.text() : String(data))
          .then((t) => window.__e2eLoopRecord(t)).catch(() => {});
      }
    } catch (e) {}
    return original(url, data);
  };
})();
"""


# ── Browser observation ──────────────────────────────────────────────────
def start_beacon_recording(world) -> list[dict]:  # noqa: ANN001
    """Record every beacon the page sends to /api/track (call before navigating)."""
    beacons: list[dict] = []
    seen: set[str] = set()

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
        if "/api/track" in request.url:
            collect(request.post_data)

    world.page.on("request", on_request)
    world.page.expose_function("__e2eLoopRecord", collect)
    world.page.add_init_script(_TAP)
    world.state.extra["loop_beacons"] = beacons
    return beacons


def datalayer_entries(page, name: str) -> list[dict]:  # noqa: ANN001
    """Entries of window.dataLayer whose `event` equals `name`."""
    entries = page.evaluate(
        "() => (window.dataLayer || []).map((e) => JSON.parse(JSON.stringify(e)))"
    )
    return [e for e in entries if isinstance(e, dict) and e.get("event") == name]


def jwt_subject(token: str) -> str:
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return json.loads(base64.urlsafe_b64decode(payload)).get("sub", "")


def session_token(world) -> str:  # noqa: ANN001
    for c in world.context.cookies():
        if c["name"] == "session":
            return c["value"]
    return ""


# ── the retention report ─────────────────────────────────────────────────
def signed_up(token: str) -> int:
    """New users of this and the last week in the retention report, which leaves visitors out."""
    since = datetime.now(UTC) - timedelta(days=7)
    body = {"from": since.strftime("%Y-%m-%dT%H:%M:%SZ"), "weeks": 2}
    cohorts = srm.ok_json(srm.post(COHORTS, body, token)).get("cohorts", [])
    return sum(int(c.get("cohortSize") or 0) for c in cohorts)
