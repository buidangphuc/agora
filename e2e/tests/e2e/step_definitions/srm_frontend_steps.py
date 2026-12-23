"""Steps for frontend/search_rating_removed.feature (changes port-search-read-model-correctness, frontend-discovery-sort-rating)."""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import PageName, timeouts
from src.pages import SearchPage
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World


def _search(world: World) -> SearchPage:
    return world.get_page(PageName.SEARCH)  # type: ignore[return-value]


def _open(world: World, query: str) -> SearchPage:
    search = _search(world)
    search.navigate_query(query)
    search.page.wait_for_load_state("networkidle")
    return search


_PHONE = {"width": 375, "height": 812}


def _open_rating(world: World, query: str = "", *, phone: bool = False) -> SearchPage:
    c = s.ctx(world)
    search = _search(world)
    if phone:
        world.page.set_viewport_size(_PHONE)
    suffix = f"&{query}" if query else ""
    world.page.goto(f"{search.url()}?q={c.keyword}{suffix}", wait_until="domcontentloaded")
    world.page.wait_for_load_state("networkidle")
    return search


def _ids(world: World, labels: list[str]) -> set[str]:
    return {f"/listing/{s.listing(world, label).id}" for label in labels}


@when("a buyer opens the search results for the rating keyword")
def open_plain(world: World) -> None:
    _open_rating(world)


@when(parsers.parse('the buyer selects "{label}" in the rating group'))
def select_rating(world: World, label: str) -> None:
    search = _search(world)
    option = search.rating_option(label, search.facets_sidebar)
    expect(option).to_be_visible(timeout=timeouts.DEFAULT)
    search.wait_until_interactive(option)
    option.click()


@then(parsers.parse('the URL contains minRating={n:d} and the results list only "{label}"'))
def url_has_rating_only(world: World, n: int, label: str) -> None:
    search = _search(world)
    expect(world.page).to_have_url(re.compile(rf".*minRating={n}"), timeout=timeouts.NAVIGATION)
    expect(search.results_wrapper).to_be_visible(timeout=timeouts.NAVIGATION)
    search.wait_for_result_count(1, timeout=timeouts.NAVIGATION)
    assert set(search.result_hrefs()) == _ids(world, [label]), search.result_hrefs()


@then(parsers.parse('"{label}" is marked selected'))
def option_selected(world: World, label: str) -> None:
    search = _search(world)
    expect(search.rating_option(label, search.facets_sidebar)).to_have_attribute(
        "data-active", "true", timeout=timeouts.DEFAULT
    )


@then("opening the same URL in a new tab shows the same results and selection")
def same_rating_in_new_tab(world: World) -> None:
    search = _search(world)
    expected = search.result_hrefs()
    other = world.context.new_page()
    try:
        other.goto(world.page.url, wait_until="domcontentloaded")
        expect(other.get_by_role("main").get_by_test_id("search-results")).to_be_visible(
            timeout=timeouts.NAVIGATION
        )
        assert sorted(search.ordered_result_hrefs(other)) == expected
        selected = (
            other.get_by_role("main")
            .get_by_test_id("facet-ratings")
            .get_by_test_id("facet-bucket")
            .filter(has_text="Từ 4 sao")
        )
        expect(selected).to_have_attribute("data-active", "true", timeout=timeouts.NAVIGATION)
    finally:
        other.close()
