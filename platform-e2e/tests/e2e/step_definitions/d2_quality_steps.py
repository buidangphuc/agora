"""Shared quality steps (layout shift, lazy images, token lint, source checks) for the
d2 UI changes: ui-phase-cart-checkout, ui-phase-orders and ui-phase-seller."""

from __future__ import annotations

from pathlib import Path

from playwright.sync_api import Page

from tests.e2e.support.world import World

REPO = Path(__file__).resolve().parents[4]
FRONTEND = REPO / "team-frontend"
CLS_SCRIPT = """
window.__cls = 0;
new PerformanceObserver((list) => {
  for (const e of list.getEntries()) if (!e.hadRecentInput) window.__cls += e.value;
}).observe({type: 'layout-shift', buffered: true});
"""


def install_cls(world: World) -> None:
    """Accumulate layout-shift entries from the start of every document."""
    if not world.state.extra.get("d2_cls_installed"):
        world.state.extra["d2_cls_installed"] = True
        world.page.add_init_script(CLS_SCRIPT)


def cls(page: Page) -> float:
    return page.evaluate("window.__cls || 0")


# ── Token lint ───────────────────────────────────────────────────────────
# ── Source inspection ────────────────────────────────────────────────────
# ── Images ───────────────────────────────────────────────────────────────
