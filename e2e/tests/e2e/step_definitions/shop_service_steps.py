"""Steps for shop/shop_service.feature (change shop-service)."""

from __future__ import annotations

import uuid
from typing import Any

from pytest_bdd import given, then, when

from src.api.services import ShopService
from tests.e2e.support import audit_support as aud
from tests.e2e.support import d2_support as d2
from tests.e2e.support import staff_support as st
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

SHOP_PERMISSIONS = ["shop.view", "shop.suspend"]


def bag(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("shop", {})


def shops(world: World, token: str | None = None) -> ShopService:
    service = ShopService(token=token)
    world.add_cleanup(service.close)
    return service


@given("a seller opens a shop")
def seller_opens_shop(world: World) -> None:
    b = bag(world)
    _, b["seller"] = d2.register("seller", "shop_seller", shop=False)
    b["shop"] = shops(world, b["seller"]).create_shop(f"Nhà Sách {uuid.uuid4().hex[:8]}")
    assert b["shop"]["status"] == "SHOP_STATUS_ACTIVE", b["shop"]
    assert b["shop"]["wardCode"], b["shop"]


@given("a staff member who may view and suspend shops")
def shop_staff_member(world: World) -> None:
    bag(world)["member"] = st.create_member_through_gateway(
        aud.admin_token(world), SHOP_PERMISSIONS
    )["token"]


@when("the member suspends the shop")
def member_suspends(world: World) -> None:
    b = bag(world)
    shop = shops(world, b["member"]).set_suspension(b["shop"]["shopId"], True, "e2e check")
    assert shop["status"] == "SHOP_STATUS_SUSPENDED", shop


@when("the seller closes and reopens the shop")
def seller_closes_and_reopens(world: World) -> None:
    b = bag(world)
    seller = shops(world, b["seller"])
    seller.close_shop(b["shop"]["shopId"])
    seller.reopen_shop(b["shop"]["shopId"])


@when("the member lifts the suspension")
def member_lifts(world: World) -> None:
    b = bag(world)
    shops(world, b["member"]).set_suspension(b["shop"]["shopId"], False)


@then("a visitor reads the shop as suspended")
def visitor_reads_suspended(world: World) -> None:
    shop = shops(world).get_shop(shopId=bag(world)["shop"]["shopId"])
    assert shop["status"] == "SHOP_STATUS_SUSPENDED", shop


@then("a visitor reads the shop as active")
def visitor_reads_active(world: World) -> None:
    shop = shops(world).get_shop(shopId=bag(world)["shop"]["shopId"])
    assert shop["status"] == "SHOP_STATUS_ACTIVE", shop


@then("the audit log has both suspension changes of the member")
def audit_has_both_changes(world: World) -> None:
    b = bag(world)
    events = aud.events_for(world, "shop", b["shop"]["shopId"], action="shop.set_suspension")
    assert len(events) == 2, events
    assert {e.get("actorId") for e in events} == {ue.user_id_of(b["member"])}, events


@when("a visitor reads the shop by id, by slug and by owner")
def visitor_reads_three_ways(world: World) -> None:
    b = bag(world)
    visitor = shops(world)
    b["read"] = [
        visitor.get_shop(shopId=b["shop"]["shopId"]),
        visitor.get_shop(slug=b["shop"]["slug"]),
        visitor.get_shop(ownerId=b["shop"]["ownerId"]),
    ]


@then("the three answers show the same shop without the ward and the reason")
def same_shop_without_ward(world: World) -> None:
    b = bag(world)
    by_id, by_slug, by_owner = b["read"]
    assert by_id == by_slug == by_owner, b["read"]
    assert by_id["shopId"] == b["shop"]["shopId"], by_id
    assert not by_id.get("wardCode") and not by_id.get("suspendReason"), by_id
