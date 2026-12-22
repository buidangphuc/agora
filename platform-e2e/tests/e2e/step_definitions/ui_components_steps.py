"""Steps for ui_components.feature: the dev-only /dev/ui component catalogue.

The catalogue needs no backend, so these run against a local `next dev`.
"""

from __future__ import annotations

from playwright.sync_api import Locator, expect
from pytest_bdd import given, then, when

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


@then("the loading button is busy and shows a spinner")
def loading_busy(world: World) -> None:
    button = _tid(world, "ui-button-loading")
    expect(button).to_have_attribute("aria-busy", "true")
    expect(button.locator(".animate-spin")).to_have_count(1)


@then("activating the loading button does not trigger its click handler")
def loading_inert(world: World) -> None:
    _activate_and_expect_no_click(world, "ui-probe-loading")


def _activate_and_expect_no_click(world: World, testid: str) -> None:
    counter = _tid(world, "ui-click-count")
    before = counter.inner_text()
    target = _tid(world, testid)
    # Pointer: a programmatic click (pointer-events:none blocks real mouse hits).
    target.evaluate("el => el.click()")
    # Keyboard: Enter and Space on the element when it can take focus.
    target.evaluate("el => el.focus()")
    world.page.keyboard.press("Enter")
    world.page.keyboard.press("Space")
    world.page.wait_for_timeout(200)
    assert counter.inner_text() == before, f"{testid} fired its click handler"
    # Sanity: the enabled probe does count, so the counter is wired.
    _tid(world, "ui-probe-enabled").click()
    expect(counter).not_to_have_text(before)


# ---------------------------------------------------------------- Focus ring
# ---------------------------------------------------------------- Data states
_STAT_HEIGHTS = "stat_heights"


def _stat_cards(world: World) -> Locator:
    return _tid(world, "ui-loading-toggle").locator("> div").first.locator("> *")


@when("the statistics switch from loading to their values")
def statistics_switch(world: World) -> None:
    cards = _stat_cards(world)
    expect(cards).to_have_count(3)
    expect(cards.first).to_have_attribute("aria-busy", "true")
    world.state.extra[_STAT_HEIGHTS] = [_box(cards.nth(i))["height"] for i in range(3)]
    _tid(world, "ui-loading-toggle-button").click()
    expect(_tid(world, "ui-loading-toggle").get_by_text("12.500.000")).to_be_visible()


@then("the height of every statistic card is unchanged")
def statistic_heights_unchanged(world: World) -> None:
    before = world.state.extra[_STAT_HEIGHTS]
    cards = _stat_cards(world)
    after = [_box(cards.nth(i))["height"] for i in range(3)]
    for b, a in zip(before, after, strict=True):
        assert abs(b - a) < 0.5, f"card height changed {before} -> {after}"


# ---------------------------------------------------------------- Modal


# ---------------------------------------------------------------- Tabs
# ---------------------------------------------------------------- Input
# ---------------------------------------------------------------- QuantityPicker


# ---------------------------------------------------------------- Pagination / Image
