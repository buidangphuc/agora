"""Steps for ui_components.feature: the dev-only /dev/ui component catalogue.

The catalogue needs no backend, so these run against a local `next dev`.
"""

from __future__ import annotations

from playwright.sync_api import Locator, expect
from pytest_bdd import given, then

from src.constants import timeouts
from tests.e2e.support.world import World


def _tid(world: World, testid: str) -> Locator:
    return world.page.get_by_test_id(testid)


def _box(locator: Locator) -> dict[str, float]:
    box = locator.bounding_box()
    assert box is not None, "element has no layout box"
    return box


@given("the UI catalogue is open")
def open_catalogue(world: World) -> None:
    base = world.settings.base_url.rstrip("/")
    response = world.page.goto(f"{base}/dev/ui", wait_until="domcontentloaded")
    assert response is not None and response.status == 200, (
        "/dev/ui must be reachable: run the frontend with `next dev` "
        f"(got {response.status if response else 'no response'})"
    )
    expect(_tid(world, "ui-section-button")).to_be_visible(timeout=timeouts.DEFAULT)
    # Interactive demos are client islands: wait until React has hydrated them.
    world.page.wait_for_function(
        "() => document.querySelector('[data-testid=\"ui-click-count\"]') !== null"
    )
    world.page.wait_for_timeout(500)


# ---------------------------------------------------------------- Button states
@then("the loading button has the same width as the idle button")
def loading_same_width(world: World) -> None:
    idle = _box(_tid(world, "ui-button-idle"))["width"]
    loading = _box(_tid(world, "ui-button-loading"))["width"]
    assert abs(idle - loading) < 0.5, f"idle width {idle}px != loading width {loading}px"


# ---------------------------------------------------------------- Focus ring
# ---------------------------------------------------------------- Data states


# ---------------------------------------------------------------- Modal


# ---------------------------------------------------------------- Tabs
# ---------------------------------------------------------------- Input
# ---------------------------------------------------------------- QuantityPicker


# ---------------------------------------------------------------- Pagination / Image
