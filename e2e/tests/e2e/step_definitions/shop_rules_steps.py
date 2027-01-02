"""Steps for shop/shop_rules.feature (change shop-rules)."""

from __future__ import annotations

import uuid
from typing import Any

import httpx
from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.api.services import AddressService, CartService, OrderService, ShopService
from src.constants import gateway_endpoints as ep
from src.constants import timeouts
from src.core.base_page import goto_streamed
from tests.e2e.flows.auth_flow import admin_url, sign_in_admin_app
from tests.e2e.support import audit_support as aud
from tests.e2e.support import d2_support as d2
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.srm_support import eventually
from tests.e2e.support.world import World

PROPAGATION_S = 60.0
SEARCH = "/platform.search.v1.SearchService/SearchListings"
SUSPENSION = "/platform.shop.v1.ShopService/SetShopSuspension"
FORBIDDEN = "Không có quyền"


def bag(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("shop_rules", {})


def _shops(world: World, token: str) -> ShopService:
    service = ShopService(token=token)
    world.add_cleanup(service.close)
    return service


def _findable(shop: dict[str, Any]) -> bool:
    resp = ue.call(SEARCH, {"query": shop["title"]})
    assert resp.status_code == 200, f"SearchListings {resp.status_code}: {resp.text[:300]}"
    return shop["listing_id"] in [h["listingId"] for h in ue.body_of(resp).get("hits", [])]


def _listing(shop: dict[str, Any]) -> dict[str, Any]:
    resp = ue.call(ep.LISTING_GET, {"id": shop["listing_id"]}, shop["token"])
    assert resp.status_code == 200, f"GetListing {resp.status_code}: {resp.text[:300]}"
    return ue.body_of(resp)["listing"]


def _selling_shop(world: World) -> dict[str, Any]:
    shop = d2.seed_shop(title=f"Shoprule{uuid.uuid4().hex[:12]}")
    shop["shop"] = _shops(world, shop["token"]).my_shop()
    eventually(lambda: _findable(shop), "the new product in the search", PROPAGATION_S)
    return shop


@given("a selling shop whose product is findable")
def first_shop(world: World) -> None:
    bag(world)["first"] = _selling_shop(world)


@given("a second selling shop whose product is findable")
def second_shop(world: World) -> None:
    bag(world)["second"] = _selling_shop(world)


@when("the owner of the first shop closes it")
def owner_closes(world: World) -> None:
    first = bag(world)["first"]
    _shops(world, first["token"]).close_shop(first["shop"]["shopId"])


@when("the owner of the first shop reopens it")
def owner_reopens(world: World) -> None:
    first = bag(world)["first"]
    _shops(world, first["token"]).reopen_shop(first["shop"]["shopId"])


@then("the product of the first shop leaves the search and is held for its shop")
def product_held(world: World) -> None:
    first = bag(world)["first"]
    eventually(
        lambda: _listing(first)["status"] == "LISTING_STATUS_HELD",
        "the product held for its shop",
        PROPAGATION_S,
    )
    reason = _listing(first)["moderation"]["reason"]
    assert reason == "MODERATION_REASON_SHOP_NOT_ACTIVE", reason
    eventually(lambda: not _findable(first), "the held product out of the search", PROPAGATION_S)


@then("the product of the first shop is findable again")
def product_back(world: World) -> None:
    first = bag(world)["first"]
    eventually(lambda: _findable(first), "the product back in the search", PROPAGATION_S)
    assert _listing(first)["status"] == "LISTING_STATUS_PUBLISHED"


@then("the owner cannot put another product on sale")
def cannot_publish(world: World) -> None:
    first = bag(world)["first"]
    resp = ue.call(
        ep.LISTING_CREATE,
        {
            "listing": {
                "title": f"Shoprule{uuid.uuid4().hex[:12]}",
                "description": "a product of a closed shop",
                "categoryId": "cat-electronics",
                "price": 100_000,
                "stock": 1,
                "status": "LISTING_STATUS_PUBLISHED",
                "currency": "VND",
            }
        },
        first["token"],
    )
    assert ue.code_of(resp) == "failed_precondition", f"{resp.status_code}: {resp.text[:300]}"


@then("the owner can still buy the product of the second shop")
def owner_buys(world: World) -> None:
    b = bag(world)
    token = b["first"]["token"]
    AddressService(token=token).create_address(
        recipient_name="Nguyen Van A",
        phone="0912345678",
        street="29 Lieu Giai",
        province="Hà Nội",
        is_default=True,
    )
    cart = CartService(token=token)
    orders = OrderService(token=token)
    world.add_cleanup(cart.close)
    world.add_cleanup(orders.close)
    cart.add_to_cart(b["second"]["listing_id"], 1)
    placed = orders.create_order({"paymentMethod": "PAYMENT_METHOD_COD"})
    assert placed.get("orders") or placed.get("order"), placed


@given("a member of a group who may view and suspend shops")
def shop_member(world: World) -> None:
    bag(world)["member"] = st.create_member_through_gateway(
        aud.admin_token(world), ["shop.view", "shop.suspend"]
    )


@given("a member of a group who may view vouchers only")
def voucher_member(world: World) -> None:
    bag(world)["voucher_member"] = st.create_member_through_gateway(
        aud.admin_token(world), ["voucher.view"]
    )


def _shop_row(world: World):
    b = bag(world)
    name = b["first"]["shop"]["name"]
    sign_in_admin_app(world, b["member"]["token"])
    goto_streamed(world.page, admin_url(world, f"/admin/shops?owner={b['first']['seller_id']}"))
    row = world.page.get_by_role("row").filter(has_text=name)
    expect(row).to_be_visible(timeout=timeouts.NAVIGATION)
    return row


@when("the shop member suspends the shop on the screen of the staff app")
def suspends_on_screen(world: World) -> None:
    _shop_row(world).get_by_role("button", name="Tạm dừng", exact=True).click()
    dialog = world.page.get_by_role("dialog")
    dialog.get_by_label("Lý do").select_option(label="Khác")
    dialog.get_by_label("Ghi chú").fill("e2e check")
    dialog.get_by_role("button", name="Tạm dừng", exact=True).click()
    expect(dialog).to_be_hidden(timeout=timeouts.NAVIGATION)


@when("the shop member lifts the suspension on the screen of the staff app")
def lifts_on_screen(world: World) -> None:
    _shop_row(world).get_by_role("button", name="Bỏ tạm dừng").click()
    dialog = world.page.get_by_role("dialog")
    dialog.get_by_role("button", name="Bỏ tạm dừng").click()
    expect(dialog).to_be_hidden(timeout=timeouts.NAVIGATION)


@then("the voucher member is refused on the shop page and by the gateway")
def voucher_member_refused(world: World) -> None:
    b = bag(world)
    sign_in_admin_app(world, b["voucher_member"]["token"])
    goto_streamed(world.page, admin_url(world, "/admin/shops"))
    expect(world.page.get_by_text(FORBIDDEN).first).to_be_visible(timeout=timeouts.NAVIGATION)
    resp: httpx.Response = ue.call(
        SUSPENSION,
        {"shopId": b["first"]["shop"]["shopId"], "suspended": True, "reason": "e2e"},
        b["voucher_member"]["token"],
    )
    assert resp.status_code == 403, f"{resp.status_code}: {resp.text[:300]}"
