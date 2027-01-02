"""Consent banner and Consent Mode v2 steps (tracking/consent*.feature).

Black box: the browser is observed through the DOM, window.dataLayer, cookies and network requests. The
edge stamps the consent from the cookie of the beacon request (`edge/gateway/internal/edge/consent_cookie_test.go`),
so the cookie the browser sends to the gateway is what is asserted here. Google hosts are mocked.
"""

from __future__ import annotations

import re
from urllib.parse import parse_qsl, unquote

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import timeouts
from tests.e2e.step_definitions.ga4_datalayer_steps import _IDLE_WAIT_MS, _start_recording
from tests.e2e.support import beacon_cookies as bc
from tests.e2e.support.world import World

_CLS_OBSERVER = """
(() => {
  window.__e2eCls = 0;
  try {
    new PerformanceObserver((list) => {
      for (const e of list.getEntries()) if (!e.hadRecentInput) window.__e2eCls += e.value;
    }).observe({ type: "layout-shift", buffered: true });
  } catch (e) {}
})();
"""
_GROUPS = ("analytics|phân tích", "marketing|tiếp thị", "personali[sz]ation|cá nhân hóa")


def _x(world: World) -> dict:
    return world.state.extra


def _banner(world: World):
    return world.page.get_by_role("dialog")


def _open_home(world: World, *, cls: bool = False) -> None:
    _start_recording(world)
    _x(world)["track_requests"] = bc.record_requests(world)
    if cls:
        world.page.add_init_script(_CLS_OBSERVER)
    world.page.goto(world.settings.base_url + "/", wait_until="domcontentloaded")
    world.page.wait_for_load_state("load", timeout=timeouts.NAVIGATION)


@when("a visitor with no consent cookie opens the home page")
def open_home(world: World) -> None:
    _open_home(world)


@when("a visitor with no consent cookie cold-loads the home page while observing layout shift")
def open_home_cls(world: World) -> None:
    _open_home(world, cls=True)
    world.page.wait_for_timeout(3_000)


@when(parsers.parse('the visitor clicks "{label}" on the consent banner'))
def click_banner_button(world: World, label: str) -> None:
    expect(_banner(world)).to_be_visible(timeout=timeouts.NAVIGATION)
    _banner(world).get_by_role("button", name=label).click()


@when("the visitor views the seeded listing and waits for the tracking queue idle window")
def view_listing(world: World) -> None:
    listing_id = world.state.listing.listing_id  # type: ignore[union-attr]
    x = _x(world)
    x["listing_id"] = listing_id
    x.setdefault("request_marks", []).append(len(x["track_requests"]))
    world.page.goto(
        f"{world.settings.base_url}/listing/{listing_id}", wait_until="domcontentloaded"
    )
    world.page.wait_for_load_state("load", timeout=timeouts.NAVIGATION)
    world.page.wait_for_timeout(_IDLE_WAIT_MS)


@when("the visitor grants personalization through the Cookie settings link")
def grant_personalization(world: World) -> None:
    world.page.get_by_text(re.compile(r"cookie settings|cài đặt cookie", re.I)).first.click()
    expect(_banner(world)).to_be_visible(timeout=timeouts.NAVIGATION)
    box = _banner(world).get_by_role("checkbox", name=re.compile(_GROUPS[2], re.I))
    box.check()
    _x(world)["grant_mark"] = len(_x(world)["track_requests"])
    _banner(world).get_by_role("button", name=re.compile("save choices|lưu lựa chọn", re.I)).click()
    world.page.wait_for_timeout(500)


# ── banner / GTM gating ──────────────────────────────────────────────────
@then("the consent banner is visible with analytics, marketing and personalization groups")
def banner_visible(world: World) -> None:
    banner = _banner(world)
    expect(banner).to_be_visible(timeout=timeouts.NAVIGATION)
    banner.get_by_role("button", name="Tùy chỉnh").click()
    for group in _GROUPS:
        expect(banner.get_by_text(re.compile(group, re.I)).first).to_be_visible()


# ── first-party beacons ──────────────────────────────────────────────────
@then("no beacon body has a consent key")
def no_consent_key(world: World) -> None:
    for batch in _x(world)["track_batches"]:
        for beacon in batch:
            assert "consent" not in beacon, f"consent key in beacon body: {beacon}"


# ── what the edge is told with each beacon ───────────────────────────────
def _assert_choice(world: World, first: int, last: int | None, personalization: str) -> None:
    world.page.wait_for_timeout(_IDLE_WAIT_MS)
    sent = [bc.cookies_of(r) for r in _x(world)["track_requests"][first:last]]
    assert sent, "no beacon was sent to the gateway"
    for cookies in sent:
        choice = dict(parse_qsl(unquote(cookies.get("agora_consent", ""))))
        assert choice.get("v") == "1" and choice.get("p") == personalization, (
            f"the gateway got the consent {choice} with a beacon of the buyer app, "
            f"want p={personalization}; cookies sent: {sorted(cookies)}"
        )


@then("the beacons sent before the change tell the gateway that personalization is refused")
def before_change(world: World) -> None:
    x = _x(world)
    _assert_choice(world, x["request_marks"][0], x["grant_mark"], "0")


@then("the beacons sent after the change tell the gateway that personalization is granted")
def after_change(world: World) -> None:
    _assert_choice(world, _x(world)["request_marks"][1], None, "1")


# ── API-level cookie / body cases ────────────────────────────────────────


@then("the cumulative layout shift is below 0.1")
def cls_below(world: World) -> None:
    cls = world.page.evaluate("() => window.__e2eCls")
    assert cls is not None and float(cls) < 0.1, f"CLS {cls}"
