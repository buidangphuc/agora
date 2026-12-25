"""Steps for frontend/discovery_ui.feature (ui-phase-discovery).

Listings are seeded through the gateway under a unique keyword and waited for in the search index.
Image requests to the object store are intercepted so cards render slow pictures without a MinIO
upload. Assertions are on the rendered page.
"""

from __future__ import annotations

import base64
import time
import uuid

from playwright.sync_api import Locator, expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.api.services import AuthService, BaseService, ListingService
from src.constants import PageName, timeouts
from src.constants import gateway_endpoints as ep
from src.core.base_page import goto_streamed
from src.models import Listing, User
from src.pages import HomePage, SearchPage
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.support.world import World

SETTINGS = get_settings()
BASE = SETTINGS.base_url.rstrip("/")
_PNG = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
)
_INDEX_WAIT_S = 90
_RESULTS = '[data-testid="search-results"]'
_CARDS = f"{_RESULTS} > .grid > div"


# ── helpers ──────────────────────────────────────────────────────────────
def _search(world: World) -> SearchPage:
    return world.get_page(PageName.SEARCH)  # type: ignore[return-value]


def _install_image_route(world: World) -> None:
    """Serve every object-store image as a real PNG, after `image_delay_ms` when set."""

    def serve(route) -> None:  # noqa: ANN001
        delay = world.state.extra.get("image_delay_ms", 0)
        if delay:
            world.page.wait_for_timeout(delay)
        route.fulfill(status=200, content_type="image/png", body=_PNG)

    world.page.route("**/listing-images/**", serve)
    world.add_cleanup(lambda: world.page.unroute_all(behavior="ignoreErrors"))


def _seed_indexed(world: World, specs: list[dict], prefix: str = "zd1") -> str:
    """Create the listings as one fresh seller and wait until all are searchable."""
    keyword = f"{prefix}{uuid.uuid4().hex[:10]}"
    token = AuthService().register(
        fake.unique_username("d1_seller"), SETTINGS.seed_password, "seller"
    )
    svc = ListingService(token=token)
    for i, spec in enumerate(specs):
        listing = Listing(
            title=f"{keyword} {spec.get('title', 'san pham')} {i}",
            category_id="cat-electronics",
            price=spec.get("price", 100_000),
            stock=10,
            status="published",
            description="Sản phẩm seed tự động cho Discovery E2E.",
        )
        lid = svc.create_listing(listing)
        keys = spec.get("image_keys")
        if keys:
            current = svc.get_listing(lid)
            current["imageKeys"] = keys
            svc.post("/platform.listing.v1.ListingService/UpdateListing", {"listing": current})
    api = BaseService()
    deadline = time.time() + _INDEX_WAIT_S
    total = 0
    while time.time() < deadline:
        resp = api.post(ep.SEARCH_LISTINGS, {"query": keyword})
        total = int((resp.get("page") or {}).get("total") or len(resp.get("hits") or []))
        if total >= len(specs):
            break
        time.sleep(2)
    api.close()
    assert total >= len(specs), f"only {total}/{len(specs)} listings indexed for {keyword!r}"
    if world.state.current_user is None:
        login_via_api(
            world, User(fake.unique_username("d1_buyer"), SETTINGS.seed_password, "buyer")
        )
    world.state.extra["disc_keyword"] = keyword
    world.state.extra["facet_keyword"] = keyword
    return keyword


def _goto(world: World, route: str, wait_until: str = "domcontentloaded") -> None:
    goto_streamed(world.page, f"{BASE}{route}", wait_until)


def _cards(world: World) -> Locator:
    return world.page.locator(_CARDS)


def _wait_cards(world: World, minimum: int = 1) -> None:
    expect(_cards(world).first).to_be_visible(timeout=timeouts.NAVIGATION)
    assert _cards(world).count() >= minimum


# ── Seeding steps ────────────────────────────────────────────────────────
@given("listings with images are indexed under one keyword")
def listings_with_images(world: World) -> None:
    _install_image_route(world)
    kw = uuid.uuid4().hex[:8]
    _seed_indexed(
        world, [{"price": 150_000, "image_keys": [f"e2e/{kw}/{i}.png"]} for i in range(8)]
    )


@given("the listing images load slowly")
def images_slow(world: World) -> None:
    world.state.extra["image_delay_ms"] = 2500


# ── Card and grid ────────────────────────────────────────────────────────
def _measure(world: World) -> list[dict]:
    return world.page.evaluate(
        """(sel) => [...document.querySelectorAll(sel)].map((card) => {
            const box = card.querySelector('.aspect-square');
            const r = box ? box.getBoundingClientRect() : null;
            return {h: card.getBoundingClientRect().height,
                    bw: r ? r.width : 0, bh: r ? r.height : 0};
        })""",
        _CARDS,
    )


@when("the buyer opens the search results while the images are still loading")
def open_results_images_pending(world: World) -> None:
    keyword = world.state.extra["disc_keyword"]
    _goto(world, f"/search?q={keyword}")
    _wait_cards(world, 8)
    world.state.extra["before"] = _measure(world)
    still_loading = world.page.evaluate(
        f"() => [...document.querySelectorAll('{_CARDS} img')].filter(i => !i.complete).length"
    )
    assert still_loading > 0, "the images had already loaded; the box was not measured before them"


@then("every card image container is already a 1:1 box")
def boxes_are_square(world: World) -> None:
    for box in world.state.extra["before"]:
        assert box["bw"] > 0 and abs(box["bw"] - box["bh"]) < 1, box


@then("no card changes height when its image loads")
def no_height_change(world: World) -> None:
    world.page.wait_for_function(
        f"() => [...document.querySelectorAll('{_CARDS} img')].every(i => i.complete && i.naturalWidth > 0)",
        timeout=timeouts.NAVIGATION,
    )
    after = _measure(world)
    before = world.state.extra["before"]
    assert len(after) == len(before)
    for b, a in zip(before, after, strict=True):
        assert abs(b["h"] - a["h"]) < 1, f"card height changed {b['h']} -> {a['h']}"


# ── Home feed ────────────────────────────────────────────────────────────
@given("a seller has just published a new product")
def new_product_published(world: World) -> None:
    token = AuthService().register(
        fake.unique_username("d1_seller"), SETTINGS.seed_password, "seller"
    )
    listing = Listing(
        title=f"zd1new{uuid.uuid4().hex[:10]}",
        category_id="cat-electronics",
        price=100_000,
        stock=10,
        status="published",
        description="Sản phẩm seed tự động cho Discovery E2E.",
    )
    ListingService(token=token).create_listing(listing)
    world.state.listing = listing


@when("a guest opens the home page")
def guest_opens_home(world: World) -> None:
    _goto(world, "/")


@then(parsers.parse('the new product has a card under "{heading}"'))
def new_product_in_feed(world: World, heading: str) -> None:
    home: HomePage = world.get_page(PageName.HOME)  # type: ignore[assignment]
    listing = world.state.listing
    assert listing and listing.listing_id, "the new product was not created"
    card = home.feed_card(heading, listing.listing_id)
    expect(card.first).to_be_visible(timeout=timeouts.NAVIGATION)
