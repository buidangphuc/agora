"""Binds seller/bulk_offer_edit.feature."""

from __future__ import annotations

import uuid

from playwright.sync_api import expect
from pytest_bdd import given, scenarios, then, when

from config.settings import get_settings
from src.constants import PageName, timeouts
from src.models import Listing, User
from src.pages import ListingDetailPage, SellerListingsPage
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.support.world import World

SETTINGS = get_settings()
OLD_PRICE = 100_000
NEW_PRICE = 123_000
OTHER_TAB_PRICE = 111_000

scenarios("seller/bulk_offer_edit.feature")


def _table(world: World) -> SellerListingsPage:
    return world.get_page(PageName.SELLER_LISTINGS)  # type: ignore[return-value]


@given(
    "a logged in seller has three published products and opened the quick edit of the product table"
)
def seller_in_quick_edit(world: World) -> None:
    sf = world.service_factory
    name = fake.unique_username("bulk_offer")
    token = sf.auth.register(name, SETTINGS.seed_password, "seller")
    sf.set_token(token)
    products = []
    for _ in range(3):
        title = f"Bulk {uuid.uuid4().hex[:10]}"
        listing_id = sf.listing.create_listing(
            Listing(title=title, price=OLD_PRICE, stock=5, status="published", description="E2E")
        )
        products.append({"id": listing_id, "title": title})
    world.state.extra["bulk"] = products
    login_via_api(world, User(name, SETTINGS.seed_password, "seller", token=token))
    page = _table(world)
    page.navigate()
    page.wait_until_interactive(page.quick_edit_button)
    page.quick_edit_button.click()


@given("the price of the third product was changed in another tab")
def changed_elsewhere(world: World) -> None:
    third = world.state.extra["bulk"][2]
    world.service_factory.listing.update_listing(third["id"], price=OTHER_TAB_PRICE)


@when("the seller types a new price for all three products and saves")
def types_and_saves(world: World) -> None:
    page = _table(world)
    for product in world.state.extra["bulk"]:
        page.quick_edit_price(product["title"]).fill(str(NEW_PRICE))
    page.quick_edit_save.click()


@then("the first two products are saved and the third shows the conflict and its stored price")
def two_saved_one_conflict(world: World) -> None:
    page = _table(world)
    first, second, third = world.state.extra["bulk"]
    expect(page.product_row(third["title"])).to_contain_text(
        "Giá đã đổi ở nơi khác", timeout=timeouts.NAVIGATION
    )
    expect(page.product_row(third["title"])).to_contain_text("111.000")
    for product in (first, second):
        expect(page.product_row(product["title"])).to_contain_text("Đã lưu")
    stored = [
        int(world.service_factory.listing.get_listing(p["id"])["price"])
        for p in (first, second, third)
    ]
    assert stored == [NEW_PRICE, NEW_PRICE, OTHER_TAB_PRICE]


@then("the product page of the first product shows its new price")
def buyer_sees_new_price(world: World) -> None:
    detail: ListingDetailPage = world.get_page(PageName.LISTING_DETAIL)  # type: ignore[assignment]
    detail.navigate(listing_id=world.state.extra["bulk"][0]["id"])
    expect(detail.price).to_contain_text("123.000", timeout=timeouts.NAVIGATION)
