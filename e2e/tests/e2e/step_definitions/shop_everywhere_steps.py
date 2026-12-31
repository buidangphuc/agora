"""Steps for shop/shop_everywhere.feature (change shop-on-listings)."""

from __future__ import annotations

import re
import uuid
from typing import Any

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.api.services import (
    AuthService,
    ChatService,
    ListingService,
    NotificationService,
    ShopService,
    new_shop_name,
    rename_shop,
)
from src.constants import routes, timeouts
from src.models import Listing
from src.utils import data as fake
from tests.e2e.support import d2_support as d2
from tests.e2e.support.srm_support import eventually
from tests.e2e.support.world import World

INDEX_WAIT_MS = 2_000
INDEX_TRIES = 22


def bag(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("everywhere", {})


def _url(world: World, path: str) -> str:
    return f"{world.settings.base_url.rstrip('/')}{path}"


def _open(world: World, path: str) -> None:
    world.page.goto(_url(world, path), wait_until="domcontentloaded")


def _shows_only_the_shop(world: World) -> None:
    b = bag(world)
    expect(world.page.get_by_text(b["name"]).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_text(b["personal"])).to_have_count(0)


@given("a seller with a personal name, a shop and a published product")
def seller_with_shop_and_product(world: World) -> None:
    b = bag(world)
    b["personal"] = f"Person {uuid.uuid4().hex[:8]}"
    auth = AuthService()
    world.add_cleanup(auth.close)
    b["seller"] = auth.register(
        fake.unique_username("everywhere"),
        world.settings.seed_password,
        "seller",
        display_name=b["personal"],
    )
    shops = ShopService(token=b["seller"])
    world.add_cleanup(shops.close)
    b["shop"] = shops.my_shop()
    b["name"] = b["shop"]["name"]
    listings = ListingService(token=b["seller"])
    world.add_cleanup(listings.close)
    b["listing_id"] = listings.create_listing(
        Listing(
            title=f"[E2E][Shop] {uuid.uuid4().hex[:8]}",
            category_id="cat-electronics",
            price=100_000,
            stock=10,
            status="published",
            description="Seed for the shop name and address scenarios.",
        )
    )


@given("a signed-in buyer of that product")
def signed_in_buyer(world: World) -> None:
    bag(world)["buyer"] = d2.seed_buyer(world, address_city=None).token


@when("the seller renames the shop")
def seller_renames(world: World) -> None:
    b = bag(world)
    b["name"] = new_shop_name()
    rename_shop(b["seller"], b["name"])


@when("the buyer opens a conversation and the seller sends a message")
def conversation_with_message(world: World) -> None:
    b = bag(world)
    buyer = ChatService(token=b["buyer"])
    seller = ChatService(token=b["seller"])
    world.add_cleanup(buyer.close)
    world.add_cleanup(seller.close)
    b["thread"] = buyer.get_or_create_thread(d2.principal_id(b["seller"]), b["listing_id"])["id"]
    seller.send_message(b["thread"], f"Hello {uuid.uuid4().hex[:8]}")


@then("the product page shows the new shop name and not the personal name")
def product_page(world: World) -> None:
    _open(world, routes.LISTING_DETAIL.format(listing_id=bag(world)["listing_id"]))
    _shows_only_the_shop(world)


@then("the shop page shows the new shop name and not the personal name")
def shop_page(world: World) -> None:
    _open(world, routes.SHOP.format(shop_id=bag(world)["shop"]["shopId"]))
    _shows_only_the_shop(world)


@then("the chat shows the new shop name and not the personal name")
def chat_page(world: World) -> None:
    _open(world, f"/chat?thread={bag(world)['thread']}")
    _shows_only_the_shop(world)


@then("the notice of the message names the new shop name and not the personal name")
def notice(world: World) -> None:
    b = bag(world)
    service = NotificationService(token=b["buyer"])
    world.add_cleanup(service.close)

    def chat_senders() -> list[str]:
        return [
            n.get("params", {}).get("senderName", "")
            for n in service.list_notifications()
            if n.get("code") == "NOTIFICATION_CODE_CHAT_MESSAGE_RECIPIENT"
        ]

    senders = eventually(chat_senders, "the notice of the message")
    assert all(sender == b["name"] for sender in senders), senders


@when("a visitor opens the shop page by the owner id sorted by rising price")
def open_by_owner(world: World) -> None:
    _open(
        world, routes.SHOP.format(shop_id=d2.principal_id(bag(world)["seller"])) + "?sort=price_asc"
    )


@when("a visitor opens the shop page by the slug")
def open_by_slug(world: World) -> None:
    _open(world, routes.SHOP.format(shop_id=bag(world)["shop"]["slug"]))


def _expect_shop_address(world: World, query: str) -> None:
    path = routes.SHOP.format(shop_id=bag(world)["shop"]["shopId"])
    expect(world.page).to_have_url(
        re.compile(re.escape(_url(world, path)) + query), timeout=timeouts.NAVIGATION
    )


@then("the address is the one with the shop id and keeps the sort")
def address_with_sort(world: World) -> None:
    _expect_shop_address(world, r"\?(.*&)?sort=price_asc")


@then("the address is the one with the shop id")
def address(world: World) -> None:
    _expect_shop_address(world, "$")


@then("the page shows the name and the product of the shop")
def name_and_product(world: World) -> None:
    b = bag(world)
    expect(world.page.get_by_role("heading", name=b["name"])).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    product = world.page.locator(f'main a[href="/listing/{b["listing_id"]}"]').first
    for _ in range(INDEX_TRIES):
        if product.count():
            break
        world.page.wait_for_timeout(INDEX_WAIT_MS)
        world.page.reload(wait_until="domcontentloaded")
    expect(product).to_be_visible(timeout=timeouts.NAVIGATION)
