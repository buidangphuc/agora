"""GA4 destination steps (tracking/ga4_destination.feature, change add-ga4-destination).

Black-box. Observed surfaces: the versioned GTM container file, HTTP responses of the frontend
(`/api/analytics/identity`, the `Content-Security-Policy` header), the browser (window.dataLayer,
CSP violation events, DOM, network requests, /api/track beacon bodies).

Stack knobs (none are read from implementation code):
  E2E_GA4_USER_ID_HMAC_KEY  the HMAC key the frontend under test runs with (reference HMAC and
                            "no key" scenarios); unset = the frontend has no key
  E2E_APP_ENV               the NEXT_PUBLIC_APP_ENV the frontend was built with (staging|production)
  FRONTEND_CONTAINER        container whose log is scanned (default agora-team-frontend-svc)
  GTM_CONTAINER_PATH        override of team-frontend/analytics/gtm-container.json
Scenarios whose deployment precondition is not met are skipped with the reason, never green.
"""

from __future__ import annotations

import base64
import hashlib
import hmac
import json
import os
import re
from pathlib import Path

import httpx
import pytest
from pytest_bdd import given, then, when

from src.constants import timeouts
from tests.e2e.step_definitions.ga4_datalayer_steps import (
    _start_recording,
)
from tests.e2e.support.world import World

_ROOT = Path(__file__).resolve().parents[4]
_CONTAINER = Path(
    os.getenv(
        "GTM_CONTAINER_PATH", str(_ROOT / "team-frontend" / "analytics" / "gtm-container.json")
    )
)
_FUNNEL = (
    "view_item_list",
    "select_item",
    "view_item",
    "add_to_cart",
    "remove_from_cart",
    "view_cart",
    "begin_checkout",
    "add_shipping_info",
    "add_payment_info",
)
_IDENTITY = "/api/analytics/identity"
_CONSENT_ON = "v=1&a=1&m=0&p=0&ts=1760000000"
_VIOLATION_RECORDER = """
(() => {
  window.__csp = [];
  document.addEventListener("securitypolicyviolation", (e) => {
    window.__csp.push({ directive: e.effectiveDirective, blocked: e.blockedURI });
  });
})();
"""


def _x(world: World) -> dict:
    return world.state.extra


def _key() -> str | None:
    return os.getenv("E2E_GA4_USER_ID_HMAC_KEY") or None


def _require_key() -> str:
    key = _key()
    if not key:
        pytest.skip(
            "needs E2E_GA4_USER_ID_HMAC_KEY (frontend must run with the same GA4_USER_ID_HMAC_KEY)"
        )
    return key  # type: ignore[return-value]


def _sub(token: str) -> str:
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return str(json.loads(base64.urlsafe_b64decode(payload))["sub"])


def _reference(key: str, principal: str) -> str:
    return hmac.new(key.encode(), principal.encode(), hashlib.sha256).hexdigest()


def _identity_get(
    world: World,
    *,
    token: str | None,
    consent: str | None,
    params: dict | None = None,
    client: httpx.Client | None = None,
) -> httpx.Response:
    cookies = []
    if token:
        cookies.append(f"session={token}")
    if consent:
        cookies.append(f"agora_consent={consent}")
    headers = {"cookie": "; ".join(cookies)} if cookies else {}
    c = client or httpx.Client(timeout=10, follow_redirects=False)
    try:
        return c.get(world.settings.base_url + _IDENTITY, headers=headers, params=params)
    finally:
        if client is None:
            c.close()


def _buyer_token(world: World) -> str:
    user = world.state.current_user
    assert user and user.token, "no logged-in buyer"
    return user.token


def _responses(world: World) -> list[httpx.Response]:
    return _x(world).setdefault("ga4d_responses", [])


# ══ GTM container ════════════════════════════════════════════════════════
def _version(data: dict) -> dict:
    return data.get("containerVersion", data)


def _tags(world: World) -> list[dict]:
    tags = _version(_x(world)["ga4d_container"]).get("tag") or []
    assert tags, "container defines no tags"
    return tags


# ══ Identity endpoint ════════════════════════════════════════════════════
@given("the GA4 identity endpoint is deployed")
def identity_deployed(world: World) -> None:
    res = _identity_get(world, token=None, consent=_CONSENT_ON)
    assert res.status_code == 204, (
        f"GET {_IDENTITY} for an anonymous caller returned {res.status_code}, expected 204 "
        "(route not deployed?)"
    )


def _call(
    world: World, *, consent: str | None, token: bool = True, params: dict | None = None
) -> httpx.Response:
    res = _identity_get(
        world, token=_buyer_token(world) if token else None, consent=consent, params=params
    )
    _responses(world).append(res)
    return res


@when("the buyer calls the identity endpoint twice with analytics consent")
def buyer_twice(world: World) -> None:
    _call(world, consent=_CONSENT_ON)
    _call(world, consent=_CONSENT_ON)


def _b64(obj: dict) -> str:
    raw = json.dumps(obj, separators=(",", ":")).encode()
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()


@then(
    "both identity responses are 200 with the same 64-char hex userId equal to the reference HMAC"
)
def stable_hmac(world: World) -> None:
    key = _require_key()
    first, second = _responses(world)[:2]
    for res in (first, second):
        assert res.status_code == 200, f"identity returned {res.status_code}: {res.text[:200]}"
    a, b = first.json()["userId"], second.json()["userId"]
    assert a == b and re.fullmatch(r"[0-9a-f]{64}", a), f"unstable or malformed userId: {a} / {b}"
    assert a == _reference(
        key, _sub(_buyer_token(world))
    ), "userId differs from HMAC-SHA256(user id, key)"


@then("the identity body contains no raw user id, email or name")
def body_no_pii(world: World) -> None:
    _require_key()
    user = world.state.current_user
    for res in _responses(world):
        body = res.text
        assert _sub(_buyer_token(world)) not in body and user.username not in body, body  # type: ignore[union-attr]
        assert not re.search(r"[\w.+-]+@[\w-]+\.[\w.-]+", body), body
        assert set(res.json()) <= {"userId"}, f"unexpected identity fields: {sorted(res.json())}"


# ══ CSP ══════════════════════════════════════════════════════════════════
def _open_recording_csp(world: World) -> None:
    _start_recording(world)
    world.page.add_init_script(_VIOLATION_RECORDER)
    resp = world.page.goto(world.settings.base_url + "/", wait_until="domcontentloaded")
    world.page.wait_for_load_state("load", timeout=timeouts.NAVIGATION)
    world.page.wait_for_timeout(2_000)
    _x(world)["ga4d_csp"] = (resp.headers.get("content-security-policy") if resp else None) or ""


@when("a visitor opens the home page while recording CSP violations")
def csp_any(world: World) -> None:
    _open_recording_csp(world)


@when("a script from an unlisted host is injected")
def inject_unlisted(world: World) -> None:
    world.page.evaluate(
        """() => { const s = document.createElement("script");
                   s.src = "https://e2e-unlisted.example.org/x.js"; document.head.appendChild(s); }"""
    )


@then("the browser blocks it and reports a CSP violation")
def blocked_with_violation(world: World) -> None:
    assert _x(world)["ga4d_csp"], "no Content-Security-Policy header on the home page"
    world.page.wait_for_function(
        "() => (window.__csp || []).some(v => String(v.blocked).includes('e2e-unlisted.example.org'))",
        timeout=timeouts.LONG,
    )


# ══ debug_mode / no IDs ══════════════════════════════════════════════════


# ══ ga_client_id in beacons ══════════════════════════════════════════════
