"""Steps of frontend/shop_storefront_ui.feature (change shop-page-featured-theme).

Black box: storefronts, listings and sellers are seeded through the gateway (reusing the
storefront-customisation seeding steps); the browser reads /shop/{id}.
"""

from __future__ import annotations

import time

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import timeouts
from tests.e2e.step_definitions.storefront_customisation_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.storefront_customisation_steps import (
    _ids,
    _seller_id,
)
from tests.e2e.support.world import World

_INDEX_WAIT_S = 45
_CARDS = 'a[href^="/listing/"]'


def _hrefs(world: World, selector: str) -> list[str]:
    return world.page.eval_on_selector_all(selector, "els => els.map(e => e.getAttribute('href'))")


def _featured_hrefs(world: World) -> list[str]:
    return _hrefs(world, f'[data-testid="featured-listings"] {_CARDS}')


def _grid_hrefs(world: World) -> list[str]:
    return world.page.evaluate(
        """() => Array.from(document.querySelectorAll('a[href^="/listing/"]'))
            .filter(a => !a.closest('[data-testid="featured-listings"]'))
            .map(a => a.getAttribute('href'))"""
    )


def _href(world: World, letter: str) -> str:
    return f"/listing/{_ids(world, letter)[0]}"


def _goto(world: World, seller_id: str) -> None:
    resp = world.page.goto(f"{world.settings.base_url}/shop/{seller_id}")
    world.state.extra["shop_status"] = resp.status if resp else None
    world.page.wait_for_load_state("networkidle")


@when(parsers.parse('a visitor opens the shop page once the shop grid lists listing "{letter}"'))
def visitor_opens_shop_when_indexed(world: World, letter: str) -> None:
    deadline = time.monotonic() + _INDEX_WAIT_S
    while True:
        _goto(world, _seller_id(world))
        if _href(world, letter) in _grid_hrefs(world) + _featured_hrefs(world):
            return
        assert time.monotonic() < deadline, f"listing {letter} never showed on the shop page"
        time.sleep(3)


@then(parsers.parse('the featured block shows the listings "{order}" in that order'))
def featured_block_order(world: World, order: str) -> None:
    expect(world.page.get_by_test_id("featured-listings")).to_be_visible(timeout=timeouts.DEFAULT)
    got = list(dict.fromkeys(_featured_hrefs(world)))
    assert got == [f"/listing/{i}" for i in _ids(world, order)], got


@then(parsers.parse('the main grid contains none of the listings "{letters}"'))
def grid_excludes(world: World, letters: str) -> None:
    grid = _grid_hrefs(world)
    assert grid, "the main grid is empty"
    for i in _ids(world, letters):
        assert f"/listing/{i}" not in grid, grid
