"""Steps for frontend/search_dynamic_facets.feature
(change add-tag-classifier-filter-enrichment, search read-model side).

Black box through the gateway (Connect JSON) and the storefront. Listings are created by a real
seller with variants; search's indexer classifies them through ai (tag classifier) and
the answers are observed only through `SearchListings` filters/facets and the /search page.
Classification is part of the async indexing path, so every observation is a bounded poll and an
absence is asserted only after a positive control proved the listing is indexed with its tags.
"""

from __future__ import annotations

from typing import Any

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.constants import PageName, timeouts
from src.pages import SearchPage
from tests.e2e.support import srm_support as s
from tests.e2e.support.srm_support import Listed
from tests.e2e.support.world import World

TITLE = "Tai nghe Bluetooth 5.3 chống ồn ANC sạc nhanh 65W GaN"
TITAN_256 = "Titan Tự Nhiên / 256GB"
NAVY_512 = "Xanh Navy / 512GB"


def _variant(name: str, stock: int) -> dict[str, Any]:
    code = "".join(ch for ch in name.upper() if ch.isalnum())[:20]
    return {"name": name, "sku": f"MLS-{code}", "price": 100_000, "stock": stock}


def _create(world: World, label: str, variants: list[tuple[str, int]]) -> Listed:
    """Publish a listing whose title carries the scenario keyword and the tag-rich text."""
    c = s.ctx(world)
    seller = s.seller_of(world)
    title = f"{c.keyword} {TITLE}"
    body: dict[str, Any] = {
        "listing": {
            "title": title,
            "categoryId": "cat-laptop",
            "price": 100_000,
            "stock": 5,
            "status": "LISTING_STATUS_PUBLISHED",
            "currency": "VND",
            "description": "mls e2e",
        }
    }
    if variants:
        body["listing"]["variants"] = [_variant(n, st) for n, st in variants]
    resp = s.post(s.LISTING + "CreateListing", body, seller.token)
    assert resp.status_code == 200, f"CreateListing {resp.status_code}: {resp.text}"
    listed = Listed(resp.json()["listing"]["id"], title)
    c.listings[label] = listed
    return listed


def _ids(world: World, filters: dict[str, str]) -> set[str]:
    resp = s.search(s.ctx(world).keyword, filters=filters, page_size=50)
    return set(s.hit_ids(resp))


def _wait_tagged(world: World, label: str) -> None:
    """Positive control: the listing is searchable AND carries SPU tags (classified)."""
    listed = s.listing(world, label)
    s.eventually(
        lambda: listed.id in _ids(world, {"tag.connectivity": "bluetooth-5-3"}),
        f"listing {label} {listed.id} to be indexed with its classified tags",
        90.0,
    )


# ── givens ───────────────────────────────────────────────────────────────


@given("published listings with different variant colors indexed for a keyword")
def colour_listings(world: World) -> None:
    _create(world, "A", [(NAVY_512, 5)])
    _create(world, "B", [(TITAN_256, 5)])
    _wait_tagged(world, "A")
    _wait_tagged(world, "B")


# ── whens ────────────────────────────────────────────────────────────────


@when("a buyer opens /search for that keyword and selects the xanh-navy bucket of the color facet")
def ui_select(world: World) -> None:
    c = s.ctx(world)
    search: SearchPage = world.get_page(PageName.SEARCH)  # type: ignore[assignment]
    search.navigate_query(c.keyword)
    search.page.wait_for_load_state("networkidle")
    group = search.facet_group("sku-color")
    expect(group).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(search.results_wrapper).to_be_visible(timeout=timeouts.NAVIGATION)
    search.wait_for_result_count(2, timeouts.NAVIGATION)
    group.locator('[data-testid="facet-bucket"][data-key="xanh-navy"]').click()
    search.page.wait_for_url(lambda url: "sku.color=xanh-navy" in url, timeout=timeouts.NAVIGATION)


# ── thens ────────────────────────────────────────────────────────────────


@then(
    "the URL contains sku.color=xanh-navy, only listings with an in-stock navy variant remain, "
    "and the selected value is shown as an active filter chip"
)
def ui_result(world: World) -> None:
    search: SearchPage = world.get_page(PageName.SEARCH)  # type: ignore[assignment]
    a, b = s.listing(world, "A"), s.listing(world, "B")
    assert "sku.color=xanh-navy" in search.page.url, search.page.url
    search.wait_for_result_count(1, timeouts.NAVIGATION)
    hrefs = search.result_hrefs()
    assert f"/listing/{a.id}" in hrefs and f"/listing/{b.id}" not in hrefs, hrefs
    expect(search.active_filters).to_contain_text("Màu sắc: Xanh navy")
    selected = search.facet_group("sku-color").locator('[data-key="xanh-navy"]')
    expect(selected).to_have_attribute("data-active", "true")
