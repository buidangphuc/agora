"""Presentational shell steps (home landing + global header)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import then

from src.constants import PageName, timeouts
from src.pages import HomePage
from tests.e2e.support.world import World


@then("the home landing shows the category bar and products")
def home_landing_renders(world: World) -> None:
    home: HomePage = world.get_page(PageName.HOME)  # type: ignore[assignment]
    expect(home.category_heading.first).to_be_visible(timeout=timeouts.DEFAULT)
    expect(home.listing_links.first).to_be_visible(timeout=timeouts.DEFAULT)


@then("the global header shows search and cart")
def header_shows_search_and_cart(world: World) -> None:
    home: HomePage = world.get_page(PageName.HOME)  # type: ignore[assignment]
    expect(home.header.search_input).to_be_visible(timeout=timeouts.DEFAULT)
    expect(home.cart_link.first).to_be_visible(timeout=timeouts.DEFAULT)
