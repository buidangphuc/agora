"""Steps for frontend/seller_shop_customisation_ui.feature (seller-shop-customisation-ui, initiative seller-centre).

The seller works in the browser on the seller app; listings are seeded through the gateway and the
saved shop is read back through GetShop and ListFeaturedListings. The buyer page is read on the buyer app.
"""

from __future__ import annotations

import tempfile
import uuid
from pathlib import Path

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.api.services import ListingService, ShopService
from src.constants import PageName, timeouts
from src.models import Listing
from src.pages import SellerShopPage
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
from tests.e2e.support.plan_support import set_seller_plan
from tests.e2e.support.world import World

_PNG = (
    b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00"
    b"\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xa7\x9a\xa0\xa0"
    b"\x00\x00\x00\x00IEND\xaeB`\x82"
)
DESKTOP = {"width": 1280, "height": 720}


def _x(world: World) -> dict:
    return world.state.extra.setdefault("ssc", {})


def _token(world: World) -> str:
    seller = world.state.seeded_seller
    assert seller and seller.token, "No seeded seller in state (needs @needsSeller)"
    return seller.token


def _seller_id(world: World) -> str:
    return _principal_id(_token(world))


def _create(token: str, title: str) -> str:
    return ListingService(token=token).create_listing(
        Listing(
            title=title,
            category_id="cat-electronics",
            price=1_000_000,
            stock=10,
            status="published",
            description="Seed for seller-shop-customisation-ui e2e.",
        )
    )


def _stored(world: World) -> dict:
    shops = ShopService()
    world.add_cleanup(shops.close)
    shop = shops.get_shop(ownerId=_seller_id(world))
    return {
        **shop,
        "theme": shop.get("theme", "").removeprefix("SHOP_THEME_").lower(),
        "featuredListingIds": ListingService().featured_listing_ids(shop["shopId"]),
    }


def _shop(world: World) -> SellerShopPage:
    return world.get_page(PageName.SELLER_SHOP)  # type: ignore[return-value]


def _open_form(world: World) -> SellerShopPage:
    world.page.set_viewport_size(DESKTOP)
    page: SellerShopPage = world.navigate_to(PageName.SELLER_SHOP)  # type: ignore[assignment]
    expect(page.tagline_input).to_be_visible(timeout=timeouts.NAVIGATION)
    page.wait_until_interactive(page.save_button)
    return page


@given("the seller owns two published listings for the shop")
def seller_two_listings(world: World) -> None:
    set_seller_plan(_token(world))
    tag = uuid.uuid4().hex[:8]
    titles = [f"[E2E] Hoa {tag} Alpha", f"[E2E] Hoa {tag} Beta"]
    ids = [_create(_token(world), t) for t in titles]
    _x(world).update(titles=titles, ids=ids, tag=tag)


@when(
    parsers.parse(
        'the seller brands the shop in the browser with a banner, tagline "{tagline}", '
        'both listings in order and theme "{theme}"'
    )
)
def brand_shop(world: World, tagline: str, theme: str) -> None:
    x = _x(world)
    page = _open_form(world)
    banner = Path(tempfile.mkdtemp()) / "banner.png"
    banner.write_bytes(_PNG)
    page.banner_file_input.set_input_files(str(banner))
    expect(page.banner_preview).to_be_visible(timeout=timeouts.NAVIGATION)
    if not page.name_input.input_value().strip():
        page.name_input.fill(f"Tiệm hoa {x['tag']}")
    page.tagline_input.fill(tagline)
    for title in x["titles"]:
        page.picker_search.fill(title)
        add = page.add_button_for(title)
        expect(add).to_be_visible(timeout=timeouts.NAVIGATION)
        add.click()
    page.theme_select.select_option(theme)
    page.save_button.click()


@then("a success toast confirms the shop information")
def info_toast(world: World) -> None:
    expect(_shop(world).saved_toast).to_be_visible(timeout=timeouts.NAVIGATION)


@when("the seller reloads the shop form")
def reload_form(world: World) -> None:
    _open_form(world)


@then(
    parsers.parse(
        'the shop form shows the same banner, tagline "{tagline}", both listings in the chosen '
        'order and theme "{theme}"'
    )
)
def form_shows(world: World, tagline: str, theme: str) -> None:
    x = _x(world)
    page = _shop(world)
    expect(page.banner_preview).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.tagline_input).to_have_value(tagline)
    expect(page.theme_select).to_have_value(theme)
    selected = page.selected_titles()
    expect(selected).to_have_count(len(x["titles"]), timeout=timeouts.NAVIGATION)
    for i, title in enumerate(x["titles"]):
        expect(selected.nth(i)).to_contain_text(title)


@then(
    parsers.parse(
        'the shop and featured products APIs return the banner, tagline "{tagline}", both listings in the chosen '
        'order and theme "{theme}"'
    )
)
def api_returns(world: World, tagline: str, theme: str) -> None:
    got = _stored(world)
    assert got.get("bannerUrl"), got
    assert got.get("tagline") == tagline, got
    assert got.get("featuredListingIds") == _x(world)["ids"], got
    assert got.get("theme") == theme, got


@then(parsers.parse('the buyer app shop page shows the tagline "{tagline}"'))
def buyer_sees_tagline(world: World, tagline: str) -> None:
    world.navigate_to(PageName.SHOP_PROFILE, shop_id=_seller_id(world))
    expect(world.page.get_by_text(tagline, exact=False).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
