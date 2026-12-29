"""Steps for frontend/seller_onboarding_ui.feature (seller-onboarding-ui, initiative p10-backend-gaps).

Black box in the browser on the seller app plus gateway read-back. Accounts are registered by
user_enforcement_support (imported only); the account-creating and admin-status steps are reused from
user_enforcement_steps through the shared `ueui` state bucket.
"""

from __future__ import annotations

import uuid

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.api.services import ShopService, address_units
from src.constants import timeouts
from src.pages.addresses_page import choose_unit
from src.pages.login_page import LoginPage
from tests.e2e.support import seller_onboarding_support as so
from tests.e2e.support.world import World

ACCEPT = "Đồng ý và trở thành Người Bán"
SESSION_COOKIE = "seller_session"
REFRESH_COOKIE = "seller_refresh"
PROVINCE = "Hồ Chí Minh"
WARD = "Phường Sài Gòn"


def _x(world: World) -> dict:
    return world.state.extra.setdefault("ueui", {})


def _seller(world: World, path: str = "") -> str:
    return f"{world.settings.seller_base_url.rstrip('/')}{path}"


def _button(world: World):
    return world.page.get_by_role("button", name=ACCEPT)


def _cookie(world: World, suffix: str) -> str:
    for c in world.context.cookies(world.settings.seller_base_url):
        if c["name"].endswith(suffix):
            return c["value"]
    return ""


def _sign_in(world: World, user: dict) -> None:
    world.context.clear_cookies()
    page = LoginPage(world.page)
    page.goto(_seller(world, "/login"))
    page.login(user["username"], user["password"])


def _track_navigation(world: World) -> None:
    visited: list[str] = []
    _x(world)["visited"] = visited
    world.page.on(
        "framenavigated", lambda f: visited.append(f.url) if f == world.page.main_frame else None
    )


@given("the buyer is signed in on the seller app")
def signed_in_seller_app(world: World) -> None:
    _sign_in(world, _x(world)["buyer"])
    world.page.wait_for_url(lambda u: "/login" not in u, timeout=timeouts.NAVIGATION)
    refresh = _cookie(world, REFRESH_COOKIE)
    assert refresh, "seller login set no seller_refresh cookie"
    _x(world)["refresh_before"] = refresh
    _track_navigation(world)


@when(parsers.parse('the buyer opens "{path}" on the seller app'))
def open_on_seller_app(world: World, path: str) -> None:
    world.page.goto(_seller(world, path), wait_until="domcontentloaded")


@when("the buyer names the shop and clicks the onboarding button")
def click_onboarding(world: World) -> None:
    button = _button(world)
    expect(button).to_be_visible(timeout=timeouts.NAVIGATION)
    LoginPage(world.page).wait_until_interactive(button)
    _x(world)["shop_name"] = f"Shop E2E {uuid.uuid4().hex[:8]}"
    world.page.get_by_label("Tên shop").fill(_x(world)["shop_name"])
    choose_unit(world.page, "Tỉnh / Thành phố", "ho chi minh", PROVINCE)
    choose_unit(world.page, "Phường / Xã", "sai gon", WARD)
    _x(world)["click_index"] = len(_x(world).get("visited", []))
    button.click()


@then("the onboarding button is shown")
def button_shown(world: World) -> None:
    expect(_button(world)).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the onboarding button is not shown")
def button_not_shown(world: World) -> None:
    expect(_button(world)).to_have_count(0)


@then(parsers.parse('the browser ends on "{path}" with the new-listing form visible'))
def ends_on_new_listing(world: World, path: str) -> None:
    world.page.wait_for_url(_seller(world, path), timeout=timeouts.NAVIGATION)
    expect(world.page.locator("#title")).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the seller_session cookie carries listing.write")
def cookie_has_scope(world: World) -> None:
    token = _cookie(world, SESSION_COOKIE)
    assert token, "no seller_session cookie"
    assert "listing.write" in so.scopes_of(token), so.scopes_of(token)


@then("the seller_refresh cookie value is unchanged")
def refresh_unchanged(world: World) -> None:
    assert _cookie(world, REFRESH_COOKIE) == _x(world)["refresh_before"]


@then(parsers.parse('the seller app shows no "{text}"'))
def shows_no_text(world: World, text: str) -> None:
    expect(world.page.get_by_text(text)).to_have_count(0)


@then("the gateway lists the buyer with the seller role")
def gateway_seller_role(world: World) -> None:
    roles = so.roles_of(world, _x(world)["buyer"]["id"])
    assert "seller" in roles, roles


@then("the seller centre renders")
def seller_centre(world: World) -> None:
    expect(world.page.get_by_text("Tổng quan gian hàng").first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then("the shop page of the buyer app shows the chosen shop name")
def shop_page_name(world: World) -> None:
    base = world.settings.base_url.rstrip("/")
    world.page.goto(f"{base}/shop/{_x(world)['buyer']['id']}", wait_until="domcontentloaded")
    expect(world.page.get_by_role("heading", name=_x(world)["shop_name"])).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then("the shop exists with the chosen name, province and ward")
def shop_exists_with_place(world: World) -> None:
    shops = ShopService(token=_cookie(world, SESSION_COOKIE))
    world.add_cleanup(shops.close)
    shop = shops.get_shop(ownerId=_x(world)["buyer"]["id"])
    units = address_units(PROVINCE)
    assert shop["name"] == _x(world)["shop_name"], shop
    assert (shop["province"], shop.get("wardCode")) == (units["province"], units["wardCode"]), shop


@then("the shop page of the buyer app shows the name and the province but no ward")
def shop_page_name_and_province(world: World) -> None:
    shop_page_name(world)
    card = world.page.get_by_role("main").get_by_test_id("shop-header-card")
    expect(card).to_contain_text(PROVINCE, timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_text(WARD)).to_have_count(0)
