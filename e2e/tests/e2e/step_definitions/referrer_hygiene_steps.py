"""Steps for frontend/referrer_hygiene.feature (change: frontend-referrer-hygiene).

Black-box: response headers via httpx, the rendered <meta name="referrer"> and window.dataLayer via
the browser, the outbound Referer through a real cross-origin navigation intercepted at the
browser context, and the guest redirect through the browser URL. Google hosts are mocked
(ga4_datalayer_steps._start_recording); the cross-origin host is a reserved .invalid name that is
fulfilled locally, so nothing leaves the machine.
"""

from __future__ import annotations

import re
from urllib.parse import urlsplit

import httpx
from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from config.settings import get_settings
from src.constants import timeouts
from tests.e2e.support.world import World

SETTINGS = get_settings()
BASE = SETTINGS.base_url.rstrip("/")
ADMIN_BASE = SETTINGS.admin_base_url.rstrip("/")


def _host(path: str) -> str:
    return ADMIN_BASE if path.startswith("/admin") else BASE


XORIGIN = "http://xorigin.e2e.invalid"


def _x(world: World) -> dict:
    return world.state.extra


def _meta(world: World) -> list[str | None]:
    loc = world.page.locator('head meta[name="referrer"]')
    return [loc.nth(i).get_attribute("content") for i in range(loc.count())]


# ── headers ──────────────────────────────────────────────────────────────────
@when(
    parsers.parse(
        'the storefront is requested at "{a}", "{b}" and "{c}" without following redirects'
    )
)
def request_paths(world: World, a: str, b: str, c: str) -> None:
    responses = {}
    with httpx.Client(follow_redirects=False, timeout=30) as client:
        for path in (a, b, c):
            responses[path] = client.get(f"{_host(path)}{path}")
    _x(world)["rh_responses"] = responses


@then(parsers.parse('every response has the header Referrer-Policy "{value}"'))
def every_has_policy(world: World, value: str) -> None:
    for path, r in _x(world)["rh_responses"].items():
        assert (
            r.headers.get("referrer-policy") == value
        ), f"{path} (HTTP {r.status_code}): Referrer-Policy = {r.headers.get('referrer-policy')!r}"


@then("every response still has a Content-Security-Policy header")
def every_has_csp(world: World) -> None:
    for path, r in _x(world)["rh_responses"].items():
        assert r.headers.get(
            "content-security-policy"
        ), f"{path}: no Content-Security-Policy header"


# ── meta referrer ────────────────────────────────────────────────────────────


# ── 403 view ─────────────────────────────────────────────────────────────────


# ── outbound Referer ─────────────────────────────────────────────────────────
_OPEN_XORIGIN = """
(url) => {
  const a = document.createElement("a");
  a.href = url; a.target = "_blank"; a.textContent = "x";
  document.body.appendChild(a);
  a.click();
}
"""


def _open_and_probe(world: World, path: str) -> None:
    seen: list[dict] = []

    def handle(route) -> None:  # noqa: ANN001
        seen.append(route.request.all_headers())
        route.fulfill(status=200, content_type="text/html", body="<html>ok</html>")

    world.context.route(re.compile(r"^http://xorigin\.e2e\.invalid/"), handle)
    world.page.goto(f"{_host(path)}{path}", wait_until="load")
    assert urlsplit(world.page.url).path == urlsplit(path).path, world.page.url
    world.page.evaluate(_OPEN_XORIGIN, f"{XORIGIN}/probe")
    deadline = timeouts.NAVIGATION / 1000
    import time

    end = time.monotonic() + deadline
    while not seen and time.monotonic() < end:
        world.page.wait_for_timeout(100)
    _x(world)["rh_xorigin"] = seen


@when(parsers.parse('the admin opens "{path}" and the page issues a cross-origin request'))
def admin_cross_origin(world: World, path: str) -> None:
    _open_and_probe(world, path)


@then("the cross-origin request was observed")
def xorigin_observed(world: World) -> None:
    assert _x(world)["rh_xorigin"], "no cross-origin request reached the interceptor"


@then("that request carries no Referer header")
def no_referer(world: World) -> None:
    headers = _x(world)["rh_xorigin"][-1]
    assert "referer" not in headers, f"Referer leaked: {headers.get('referer')!r}"


@then("that request carries a Referer header that is only the site origin")
def origin_only_referer(world: World) -> None:
    headers = _x(world)["rh_xorigin"][-1]
    assert headers.get("referer") == f"{BASE}/", f"Referer = {headers.get('referer')!r}"


# ── dataLayer ────────────────────────────────────────────────────────────────
_LAYER = "() => Array.from(window.dataLayer || [], (e) => JSON.parse(JSON.stringify(e)))"


def _walk(node, out: list[tuple[str, str]]) -> None:
    if isinstance(node, dict):
        for k, v in node.items():
            if k in ("page_location", "page_referrer") and isinstance(v, str):
                out.append((k, v))
            _walk(v, out)
    elif isinstance(node, list):
        for v in node:
            _walk(v, out)


def _snapshot(world: World, path: str) -> None:
    page = world.page
    expect(page).to_have_url(re.compile(rf"{re.escape(ADMIN_BASE)}{path}"))
    page.wait_for_load_state("networkidle", timeout=timeouts.NAVIGATION)
    entries = page.evaluate(_LAYER)
    _x(world).setdefault("rh_layers", []).append((path, entries))
    found: list[tuple[str, str]] = []
    _walk(entries, found)
    _x(world).setdefault("rh_pushed", []).extend(found)


# ── guest returnUrl ──────────────────────────────────────────────────────────
