"""Steps for frontend/account_ui.feature (ui-phase-account).

A signed-in buyer is registered through the gateway and the session cookie is injected (fast); the
assertions are on the layout a real browser measures.
"""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import timeouts
from src.core.base_page import goto_streamed
from tests.e2e.step_definitions.account_steps import _shell, _sign_in_buyer
from tests.e2e.support.world import World

SETTINGS = get_settings()
BASE = SETTINGS.base_url.rstrip("/")
_PHONE = {"width": 375, "height": 812}


# ── helpers ──────────────────────────────────────────────────────────────
def _goto(world: World, route: str) -> None:
    goto_streamed(world.page, f"{BASE}{route}")


# ── Following ────────────────────────────────────────────────────────────
@given("a signed-in buyer")
def signed_in_buyer(world: World) -> None:
    _sign_in_buyer(world)


# ── Layout, CLS and tokens ───────────────────────────────────────────────
_ROUTES = [
    "/login",
    "/register",
    "/account/addresses",
    "/account/security",
    "/account/referral",
    "/account/following",
    "/favorites",
    "/notifications",
    "/vouchers",
]


@when(parsers.parse('the buyer loads "{route}" over a throttled network'))
def load_throttled(world: World, route: str) -> None:
    cdp = world.context.new_cdp_session(world.page)
    cdp.send("Network.enable")
    cdp.send(
        "Network.emulateNetworkConditions",
        {
            "offline": False,
            "latency": 300,
            "downloadThroughput": 200_000,
            "uploadThroughput": 100_000,
        },
    )
    cdp.send("Emulation.setCPUThrottlingRate", {"rate": 4})
    # Shifts are attributed to the page content (<main>): the global disclaimer banner above it
    # re-wraps once its web font loads, which is outside these routes.
    world.page.add_init_script("""window.__cls = 0;
        new PerformanceObserver((l) => { for (const e of l.getEntries()) {
          if (e.hadRecentInput) continue;
          const inMain = e.sources.some((s) => { const n = s.node && (s.node.nodeType === 3
            ? s.node.parentElement : s.node); return n && n.closest && n.closest('main'); });
          if (inMain) window.__cls += e.value; } })
          .observe({type: 'layout-shift', buffered: true});""")
    world.page.goto(f"{BASE}{route}", wait_until="load")
    expect(_shell(world).menu).to_be_visible(timeout=timeouts.NAVIGATION)
    world.page.wait_for_timeout(3000)


@then("the measured layout shift of the page is 0")
def cls_zero(world: World) -> None:
    cls = world.page.evaluate("() => window.__cls")
    assert cls == 0, f"cumulative layout shift is {cls}, expected 0"


@when("each account and auth route and the vouchers page is rendered at 375px wide")
def render_routes_on_phone(world: World) -> None:
    world.page.set_viewport_size(_PHONE)
    widths: dict[str, int] = {}
    overflows: dict[str, int] = {}
    for route in _ROUTES:
        _goto(world, route)
        world.page.wait_for_load_state("networkidle")
        widths[route] = world.page.evaluate("() => document.documentElement.scrollWidth")
        overflows[route] = world.page.evaluate(
            "() => { const m = document.querySelector('main'); return m.scrollWidth - m.clientWidth; }"
        )
    world.state.extra["scroll_widths"] = widths
    world.state.extra["content_overflows"] = overflows


@then("none of them is wider than 375px and none has content that scrolls sideways")
def none_wider(world: World) -> None:
    wide = {r: w for r, w in world.state.extra["scroll_widths"].items() if w > _PHONE["width"]}
    assert not wide, f"routes with horizontal page scroll at 375px: {wide}"
    overflowing = {r: o for r, o in world.state.extra["content_overflows"].items() if o > 0}
    assert not overflowing, f"routes whose main content overflows at 375px: {overflowing}"
