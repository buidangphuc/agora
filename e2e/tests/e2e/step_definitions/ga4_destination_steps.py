"""GA4 destination steps (tracking/ga4_destination.feature, change add-ga4-destination).

Black-box: the `Content-Security-Policy` of the storefront is observed in the browser through CSP
violation events.
"""

from __future__ import annotations

from pytest_bdd import then, when

from src.constants import timeouts
from tests.e2e.step_definitions.ga4_datalayer_steps import (
    _start_recording,
)
from tests.e2e.support.world import World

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
