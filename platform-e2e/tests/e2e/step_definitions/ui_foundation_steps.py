"""Steps for ui_foundation.feature: design-token colours and the 404 shell."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import timeouts
from tests.e2e.support.world import World


# For every element whose class list uses the action-primary alias, read the
# property that alias drives (bg-* -> background, text-* -> colour).
@when(parsers.parse('the visitor opens the unknown route "{route}"'))
def open_unknown_route(world: World, route: str) -> None:
    base = world.settings.base_url.rstrip("/")
    response = world.page.goto(f"{base}{route}", wait_until="domcontentloaded")
    world.state.extra["last_response"] = response


@then(parsers.parse("the response status is {status:d}"))
def response_status_is(world: World, status: int) -> None:
    response = world.state.extra["last_response"]
    assert response is not None, "navigation produced no response"
    assert response.status == status, f"expected HTTP {status}, got {response.status}"


@then("a not-found result with a link back to home is shown")
def not_found_result_shown(world: World) -> None:
    expect(world.page.get_by_text("Không tìm thấy trang")).to_be_visible(timeout=timeouts.DEFAULT)
    home_link = world.page.get_by_role("link", name="Về trang chủ")
    expect(home_link).to_be_visible(timeout=timeouts.DEFAULT)
    expect(home_link).to_have_attribute("href", "/")
