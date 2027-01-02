"""Favourite hearts (change: buyer-favourite-state)."""

from __future__ import annotations

import re
import uuid
from urllib.parse import urlsplit

from playwright.sync_api import Locator, expect
from pytest_bdd import given, then, when

from config.settings import get_settings
from src.api.services import AuthService, BaseService, ListingService
from src.api.services.engagement_service import EngagementService
from src.constants import gateway_endpoints as ep
from src.constants import timeouts
from src.models import Listing, User
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.support.apps import app_url
from tests.e2e.support.srm_support import eventually
from tests.e2e.support.world import World

SETTINGS = get_settings()
_SAVED = re.compile("Yêu Thích|bỏ thích", re.IGNORECASE)


def _x(world: World) -> dict:
    return world.state.extra


def _path(world: World) -> str:
    return f"/search?q={_x(world)['fh_keyword']}"


def _heart(world: World, name: str) -> Locator:
    return world.page.get_by_role("button", name=name, exact=True).first


@given("a searchable listing for the hearts")
def searchable_listing(world: World) -> None:
    keyword = f"zfh{uuid.uuid4().hex[:10]}"
    token = AuthService().register(
        fake.unique_username("fh_seller"), SETTINGS.seed_password, "seller"
    )
    listing_id = ListingService(token=token).create_listing(
        Listing(
            title=f"{keyword} san pham",
            category_id="cat-electronics",
            price=120_000,
            stock=5,
            status="published",
            description="Sản phẩm cho E2E trái tim yêu thích.",
        )
    )
    api = BaseService()
    eventually(
        lambda: api.post(ep.SEARCH_LISTINGS, {"query": keyword}).get("hits"),
        f"listing {listing_id} to be searchable",
        90.0,
    )
    api.close()
    _x(world).update(fh_keyword=keyword, fh_listing_id=listing_id)


@given("a signed-in buyer who saved that listing")
def buyer_saved_listing(world: World) -> None:
    user = login_via_api(
        world, User(fake.unique_username("fh_buyer"), SETTINGS.seed_password, "buyer")
    )
    EngagementService(token=user.token).toggle_favorite(_x(world)["fh_listing_id"])
    _x(world)["fh_token"] = user.token


@when("the buyer opens the search results with that listing")
@when("an anonymous visitor opens the search results with that listing")
def open_results(world: World) -> None:
    world.page.goto(app_url(SETTINGS, _path(world)), wait_until="domcontentloaded")


@then("the heart of the listing is full and at least 44 px")
def heart_full(world: World) -> None:
    heart = _heart(world, "Bỏ thích")
    expect(heart).to_have_attribute("aria-pressed", "true", timeout=timeouts.NAVIGATION)
    box = heart.bounding_box()
    assert box and box["width"] >= 44 and box["height"] >= 44, box


@when("the buyer clicks the heart of the listing")
def click_full_heart(world: World) -> None:
    _heart(world, "Bỏ thích").click()


@then("the removal is told and the listing is not among the saved ones")
def removal_told(world: World) -> None:
    expect(world.page.get_by_text("Đã bỏ thích sản phẩm.")).to_be_visible(timeout=timeouts.DEFAULT)
    expect(_heart(world, "Yêu thích")).to_be_visible(timeout=timeouts.DEFAULT)
    saved = EngagementService(token=_x(world)["fh_token"]).list_favorites()
    assert _x(world)["fh_listing_id"] not in saved.get("listingIds", []), saved


@when("the visitor clicks the empty heart of the listing")
def click_empty_heart(world: World) -> None:
    world.page.wait_for_load_state("networkidle")
    _heart(world, "Yêu thích").click()


@then("the browser is back on the search results with that listing")
def back_on_results(world: World) -> None:
    world.page.wait_for_url(
        lambda u: f"{urlsplit(u).path}?{urlsplit(u).query}" == _path(world),
        timeout=timeouts.NAVIGATION,
    )
    expect(_heart(world, "Yêu thích")).to_be_visible(timeout=timeouts.DEFAULT)


@then("no favourite message is shown")
def no_message(world: World) -> None:
    expect(world.page.get_by_text(_SAVED)).to_have_count(0)
