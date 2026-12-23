"""Buyer journey steps: login (API), search, add to cart, checkout."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import PageName, timeouts
from src.pages import CartPage, SearchPage
from tests.e2e.flows import login_via_api, scenario_buyer
from tests.e2e.support.world import World


@given("a buyer is logged in")
def buyer_logged_in(world: World) -> None:
    buyer = scenario_buyer(world)
    login_via_api(world, buyer)


@given("a listing has been seeded via the API")
def listing_seeded(world: World) -> None:
    # Seeded by the @needsListing tag hook (seed_by_tags fixture).
    assert world.state.listing and world.state.listing.listing_id, "No seeded listing in state"


@when(parsers.parse('the buyer searches for "{term}"'))
def buyer_searches(world: World, term: str) -> None:
    world.state.search_term = term
    home = world.navigate_to(PageName.HOME)
    home.search_for(term)  # type: ignore[attr-defined]


@when("the buyer opens the cart")
def buyer_opens_cart(world: World) -> None:
    world.navigate_to(PageName.CART)


@when("the buyer proceeds to checkout")
def buyer_proceeds_to_checkout(world: World) -> None:
    cart: CartPage = world.get_page(PageName.CART)  # type: ignore[assignment]
    expect(cart.checkout_link).to_be_visible(timeout=timeouts.DEFAULT)
    cart.proceed_to_checkout()


@then("the search results page displays matching products")
def search_results_displayed(world: World) -> None:
    search: SearchPage = world.get_page(PageName.SEARCH)  # type: ignore[assignment]
    expect(search.results.cards.first).to_be_visible(timeout=timeouts.DEFAULT)
