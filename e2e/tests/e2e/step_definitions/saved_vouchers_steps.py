"""Steps of frontend/saved_vouchers.feature (changes saved-vouchers and platform-voucher-delete).

The buyer saves the voucher in the browser and the admin deletes it in the admin app; the shop, the
cart and the order go through the gateway.
"""

from __future__ import annotations

import re
import time
from typing import Any

from playwright.sync_api import Locator, expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages.admin_vouchers_page import AdminVouchersPage
from tests.e2e.flows.auth_flow import session_cookies, sign_in_admin_app
from tests.e2e.support import audit_support as aud
from tests.e2e.support import multishop_support as ms
from tests.e2e.support import oic_order_support as s
from tests.e2e.support.world import World

SHOP = "saved-voucher-shop"
SECTION = "Voucher của bạn"


def _st(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("saved_vouchers", {"oic": s.OicWorld()})


def _oic(world: World) -> s.OicWorld:
    return _st(world)["oic"]


def _open(world: World, path: str) -> None:
    world.page.goto(f"{world.settings.base_url.rstrip('/')}{path}", wait_until="domcontentloaded")


def _cards(scope: Any, code: str) -> Locator:
    return scope.locator(f'[data-testid="voucher-card"][data-code="{code}"]')


def _mine(world: World) -> Locator:
    return _cards(world.page.get_by_role("region", name=SECTION), _st(world)["code"])


@given(parsers.parse("a platform voucher worth {amount:d} off that can be saved"))
def platform_voucher(world: World, amount: int) -> None:
    w = _oic(world)
    st = _st(world)
    st["admin"] = s.login_admin(w)
    st["code"] = ms.seed_voucher(
        w, st["admin"], "VOUCHER_SCOPE_PLATFORM", ms.fresh_code("SAVE"), fixed=amount
    )


@given(
    parsers.parse("a buyer with a listing priced {price:d} in the cart who opens the vouchers page")
)
def buyer_on_vouchers(world: World, price: int) -> None:
    w = _oic(world)
    seller = s.register(w, SHOP, "seller")
    s.create_listing(w, SHOP, seller, 10, price=price)
    buyer = s.register(w, "buyer", "buyer")
    ms.create_address(w, buyer, "Đà Nẵng")
    s.add_to_cart(w, buyer, SHOP, 1)
    world.context.clear_cookies()
    world.context.add_cookies(
        [
            *session_cookies(world.settings, buyer.token),
            {
                "name": "agora_consent",
                "value": f"v=1&a=1&m=0&p=0&ts={int(time.time())}",
                "url": world.settings.base_url,
            },
        ]
    )
    _open(world, "/vouchers")


@when("the buyer saves the voucher")
def save_voucher(world: World) -> None:
    card = _cards(world.page, _st(world)["code"]).first
    button = card.get_by_role("button", name="Lưu", exact=True)
    expect(button).to_be_visible(timeout=timeouts.NAVIGATION)
    AdminVouchersPage(world.page).wait_until_interactive(button)
    button.click()
    expect(card.get_by_role("button", name="Đã lưu", exact=True)).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then(parsers.parse('the voucher is in "{section}" after a reload'))
def voucher_in_section(world: World, section: str) -> None:
    assert section == SECTION
    _open(world, "/vouchers")
    expect(_mine(world)).to_have_count(1, timeout=timeouts.NAVIGATION)
    expect(_mine(world).get_by_role("button", name="Đã lưu", exact=True)).to_be_visible()


@then(parsers.parse('the cart dialog offers the voucher under "{group}"'))
def cart_offers(world: World, group: str) -> None:
    _open(world, "/cart")
    opener = world.page.get_by_role("button", name="Chọn hoặc nhập mã")
    expect(opener).to_be_visible(timeout=timeouts.NAVIGATION)
    AdminVouchersPage(world.page).wait_until_interactive(opener)
    opener.click()
    options = world.page.get_by_role("dialog").get_by_role("group", name=group)
    expect(options.get_by_role("radio", name=re.compile(_st(world)["code"]))).to_have_count(1)


@when("the buyer places an order with the saved voucher")
def place_order(world: World) -> None:
    w = _oic(world)
    st = _st(world)
    resp = ms.place(w, w.actors["buyer"], {"platform": st["code"]})
    orders = s.ok(resp).get("orders", [])
    assert len(orders) == 1, resp.text[:300]
    st["order_id"] = orders[0]["id"]


@when("an admin stops the voucher and deletes it in the admin app")
def admin_deletes(world: World) -> None:
    w = _oic(world)
    st = _st(world)
    admin = st["admin"]
    voucher = s.ok(s.post(w, admin, s.PROMO, "GetVoucher", {"code": st["code"]}))["voucher"]
    s.ok(s.post(w, admin, s.PROMO, "DeactivateVoucher", {"voucherId": voucher["id"]}))
    sign_in_admin_app(world, admin.token)
    page = AdminVouchersPage(world.page)
    page.navigate()
    row = page.find_row(st["code"])
    assert row is not None, f"voucher {st['code']} is not listed"
    page.press(row, re.compile(r"^Xoá voucher$"))
    page.press(page.dialog.first, re.compile(r"^Xác nhận xoá$"))
    expect(page.dialog).to_have_count(0, timeout=timeouts.NAVIGATION)


@then("the admin list no longer has the voucher")
def admin_list_without(world: World) -> None:
    page = AdminVouchersPage(world.page)
    page.navigate()
    assert page.count_rows(_st(world)["code"]) == 0


@then("the vouchers page of the buyer no longer has the voucher")
def buyer_page_without(world: World) -> None:
    _open(world, "/vouchers")
    expect(world.page.get_by_role("heading", name="Kho Voucher")).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(_cards(world.page, _st(world)["code"])).to_have_count(0)


@then(parsers.parse("the placed order still shows a platform discount of {amount:d}"))
def order_keeps_discount(world: World, amount: int) -> None:
    w = _oic(world)
    order = s.get_order(w, w.actors["buyer"], _st(world)["order_id"])
    assert ms.n(order.get("platformDiscountAmount")) == amount, order


@then("audit holds one voucher.delete event for the voucher")
def audit_event(world: World) -> None:
    st = _st(world)
    aud.assert_one_event(
        world,
        target_type="voucher",
        target_id=st["code"],
        action="voucher.delete",
        actor_id=st["admin"].user_id,
        metadata={"used": "true"},
    )
