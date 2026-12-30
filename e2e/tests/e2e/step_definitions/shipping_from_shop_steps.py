"""Steps for order/shipping_from_shop.feature (change shipping-from-shop)."""

from __future__ import annotations

import re
from datetime import datetime

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.api.services import address_units
from src.constants import timeouts
from src.pages import OrderDetailPage, SellerOrderDetailPage
from src.pages.admin_orders_page import AdminOrdersPage
from tests.e2e.flows.auth_flow import admin_url, session_cookies, sign_in_admin_app
from tests.e2e.support import audit_support as aud
from tests.e2e.support import multishop_support as ms
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import shipping_support as ship
from tests.e2e.support import staff_support as st
from tests.e2e.support.vietnam_time import VIETNAM
from tests.e2e.support.world import World


@given(
    parsers.parse('a seller in "{province}" with shop "{shop}" selling a listing priced {price:d}')
)
def shop_in_province(msw: s.OicWorld, province: str, shop: str, price: int) -> None:
    seller = s.register(msw, "shop", "seller", province=province)
    msw.actors[f"shop-{shop}"] = seller
    listing = s.create_listing(msw, f"shop-{shop}", seller, 50, price=price)
    ship.wait_ship_from(listing["id"], province)


@when(parsers.parse('"{label}" previews the whole cart'))
def preview_cart(msw: s.OicWorld, label: str) -> None:
    resp = s.post(msw, msw.actors[label], s.ORDER, "PreviewCheckout", {})
    msw.data["preview"] = s.ok(resp)


def _placed(msw: s.OicWorld, label: str = "b1") -> list[dict]:
    return [s.get_order(msw, msw.actors[label], o["id"]) for o in msw.data["ms"]["placed"][label]]


@then(
    parsers.parse('the shop "{shop}" group and order cost {fee:d} and are sent from "{province}"')
)
def group_and_order_fee(msw: s.OicWorld, shop: str, fee: int, province: str) -> None:
    seller_id = msw.actors[f"shop-{shop}"].user_id
    preview = msw.data["preview"]
    [group] = [g for g in preview.get("groups", []) if g["sellerId"] == seller_id]
    [order] = [o for o in _placed(msw) if o["sellerId"] == seller_id]
    assert ms.n(group.get("shippingFee")) == fee, preview
    assert ms.n(order.get("shippingFee")) == fee, order
    assert order.get("shipFromProvince") == address_units(province)["province"], order
    assert order.get("shipFromName") == province, order


@then("the total of the preview equals the sum of the two orders")
def preview_total(msw: s.OicWorld) -> None:
    orders = _placed(msw)
    assert len(orders) == 2, orders
    total = sum(ms.n(o.get("totalAmount")) for o in orders)
    assert ms.n(msw.data["preview"].get("totalAmount")) == total, (msw.data["preview"], orders)


def _sign_in(world: World, token: str) -> None:
    world.context.clear_cookies()
    world.context.add_cookies(session_cookies(world.settings, token))


def _names_origin_and_day(world: World, msw: s.OicWorld, province: str) -> None:
    [order] = _placed(msw)
    promised = datetime.fromisoformat(order["estimatedDeliveryAt"][:19] + "+00:00")
    day = promised.astimezone(VIETNAM).strftime("%d/%m/%Y")
    body = world.page.locator("body")
    for pattern in (rf"Gửi từ\s*:?\s*{province}", rf"Dự kiến giao\s*:?\s*{day}"):
        expect(body).to_contain_text(
            re.compile(pattern), use_inner_text=True, timeout=timeouts.NAVIGATION
        )


@then(
    parsers.parse('the order page of the buyer "{label}" names "{province}" and the promised day')
)
def buyer_page(world: World, msw: s.OicWorld, label: str, province: str) -> None:
    [order] = _placed(msw, label)
    _sign_in(world, msw.actors[label].token)
    OrderDetailPage(world.page).navigate(order_id=order["id"])
    _names_origin_and_day(world, msw, province)


@then(
    parsers.parse(
        'the order page of the seller of shop "{shop}" names "{province}" and the promised day'
    )
)
def seller_page(world: World, msw: s.OicWorld, shop: str, province: str) -> None:
    [order] = _placed(msw)
    _sign_in(world, msw.actors[f"shop-{shop}"].token)
    SellerOrderDetailPage(world.page).navigate(order_id=order["id"])
    _names_origin_and_day(world, msw, province)


@then(
    parsers.parse(
        'the order page of a staff member with order.view names "{province}" and the promised day'
    )
)
def staff_page(world: World, msw: s.OicWorld, province: str) -> None:
    [order] = _placed(msw)
    member = st.create_member_through_gateway(aud.admin_token(world), ["order.view"])
    world.context.clear_cookies()
    sign_in_admin_app(world, member["token"])
    AdminOrdersPage(world.page).goto(admin_url(world, f"/admin/orders/{order['id']}"))
    _names_origin_and_day(world, msw, province)
