"""Seller cockpit steps (OpenSpec change `ui-phase-seller`).

Shell (sidebar / Drawer / shop card), Workplace, product Table List, delete
Modal, listing-studio validation, Magic Listing assist, order Table List and
detail, analytics range, wallet payout, shop profile and the 375px layout.

Every step is driven through the page objects in `src/pages/seller_*.py`; seed
state comes from the `needsSeller` / `needsListing` / `needsOrder` tags.
"""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import PageName, timeouts
from src.pages import (
    SellerListingsPage,
    SellerNewListingPage,
    SellerOrderDetailPage,
    SellerOrdersPage,
    SellerShopPage,
    SellerWalletPage,
)
from tests.e2e.support.world import World

DESKTOP = {"width": 1280, "height": 720}
PHONE = {"width": 375, "height": 812}


def _workplace(world: World) -> SellerListingsPage:
    page = world.get_page(PageName.SELLER_LISTINGS)
    return page  # type: ignore[return-value]


def _new_listing(world: World) -> SellerNewListingPage:
    return world.get_page(PageName.SELLER_NEW_LISTING)  # type: ignore[return-value]


def _orders(world: World) -> SellerOrdersPage:
    return world.get_page(PageName.SELLER_ORDERS)  # type: ignore[return-value]


def _detail(world: World) -> SellerOrderDetailPage:
    return world.get_page(PageName.SELLER_ORDER_DETAIL)  # type: ignore[return-value]


def _wallet(world: World) -> SellerWalletPage:
    return world.get_page(PageName.SELLER_WALLET)  # type: ignore[return-value]


def _shop(world: World) -> SellerShopPage:
    return world.get_page(PageName.SELLER_SHOP)  # type: ignore[return-value]


def _no_horizontal_scroll(world: World) -> bool:
    return bool(
        world.page.evaluate(
            "document.documentElement.scrollWidth <= document.documentElement.clientWidth"
        )
    )


# ── Shell ────────────────────────────────────────────────────────────────


@when("the seller opens the seller workplace at a 375px viewport")
def open_workplace_phone(world: World) -> None:
    world.page.set_viewport_size(PHONE)
    world.navigate_to(PageName.SELLER_LISTINGS)
    expect(_workplace(world).menu_button).to_be_visible(timeout=timeouts.NAVIGATION)


@when("the seller taps the menu button")
def tap_menu_button(world: World) -> None:
    page = _workplace(world)
    page.wait_until_interactive(page.menu_button)
    page.menu_button.click()


@then("a navigation dialog lists the seller links and no sidebar is shown inline")
def drawer_lists_links(world: World) -> None:
    page = _workplace(world)
    expect(page.drawer).to_be_visible(timeout=timeouts.DEFAULT)
    expect(page.drawer.get_by_role("link", name="Quản lý đơn hàng")).to_be_visible()
    expect(page.sidebar).to_be_hidden()


@when(parsers.parse('the seller chooses "{name}" in the drawer'))
def choose_in_drawer(world: World, name: str) -> None:
    _workplace(world).drawer.get_by_role("link", name=name).click()


@then(parsers.parse('the browser is on "{path}" and the drawer is closed'))
def on_path_drawer_closed(world: World, path: str) -> None:
    expect(world.page).to_have_url(
        re.compile(rf".*{re.escape(path)}$"), timeout=timeouts.NAVIGATION
    )
    expect(_workplace(world).drawer).to_be_hidden()


@then(parsers.parse('the shop card shows "{name}"'))
def shop_card_shows(world: World, name: str) -> None:
    expect(_workplace(world).shop_name).to_have_text(name, timeout=timeouts.NAVIGATION)


# ── Workplace ────────────────────────────────────────────────────────────
@then(parsers.parse('the browser lands on "{path}"'))
def browser_lands_on(world: World, path: str) -> None:
    expect(world.page).to_have_url(
        re.compile(rf".*{re.escape(path)}(\?.*)?$"), timeout=timeouts.NAVIGATION
    )


# ── Delete confirm Modal ─────────────────────────────────────────────────


# ── Listing studio ───────────────────────────────────────────────────────
@then("a success toast confirms the save")
def save_toast(world: World) -> None:
    expect(_new_listing(world).saved_toast).to_be_visible(timeout=timeouts.NAVIGATION)


@then("a success state offers a link to the seller's listings")
def create_success_state(world: World) -> None:
    page = _new_listing(world)
    expect(page.success_result).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_role("link", name="Xem danh sách")).to_have_attribute(
        "href", "/seller"
    )


# ── Magic Listing ────────────────────────────────────────────────────────
@when("the seller applies all AI suggestions")
def apply_all_suggestions(world: World) -> None:
    _new_listing(world).magic_apply_all.click()


# ── Orders ───────────────────────────────────────────────────────────────


@when("the seller reloads the page")
def reload_page(world: World) -> None:
    world.page.reload(wait_until="domcontentloaded")


@when("the seller opens the detail of their order")
def open_order_detail(world: World) -> None:
    order_id = world.state.order_id or world.state.extra.get("order_id", "")
    assert order_id, "scenario must be tagged @needsOrder"
    world.page.set_viewport_size(DESKTOP)
    world.navigate_to(PageName.SELLER_ORDER_DETAIL, order_id=order_id)
    expect(_detail(world).packing_slip).to_be_visible(timeout=timeouts.NAVIGATION)


@when("the seller hands the order to the carrier")
def hand_over_order(world: World) -> None:
    page = _detail(world)
    page.ship_button.click()
    page.confirm_ship.click()


@then("a success toast appears and the stepper shows the order as shipped")
def shipped_feedback(world: World) -> None:
    page = _detail(world)
    expect(page.shipped_toast).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.current_step).to_contain_text("Đang giao", timeout=timeouts.NAVIGATION)
    expect(page.ship_button).to_have_count(0)


# ── Analytics ────────────────────────────────────────────────────────────


# ── Wallet ───────────────────────────────────────────────────────────────


# ── Shop profile ─────────────────────────────────────────────────────────


# ── Responsive 375px ─────────────────────────────────────────────────────
@when(parsers.parse('the seller opens "{path}" at a 375px viewport'))
def open_path_phone(world: World, path: str) -> None:
    world.page.set_viewport_size(PHONE)
    world.page.goto(f"{world.settings.base_url}{path}", wait_until="networkidle")


@when("the seller opens their order detail at a 375px viewport")
def open_order_detail_phone(world: World) -> None:
    order_id = world.state.order_id or world.state.extra.get("order_id", "")
    assert order_id, "scenario must be tagged @needsOrder"
    world.page.set_viewport_size(PHONE)
    world.navigate_to(PageName.SELLER_ORDER_DETAIL, order_id=order_id)
    expect(_detail(world).packing_slip).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the page has no horizontal scroll")
def no_horizontal_scroll(world: World) -> None:
    assert _no_horizontal_scroll(world), "document is wider than the 375px viewport"


@when("the seller scrolls the new listing form to the middle at 375px")
def scroll_form_middle(world: World) -> None:
    world.page.set_viewport_size(PHONE)
    page: SellerNewListingPage = world.navigate_to(PageName.SELLER_NEW_LISTING)  # type: ignore[assignment]
    expect(page.title_input).to_be_visible(timeout=timeouts.DEFAULT)
    world.page.evaluate("window.scrollTo(0, document.body.scrollHeight / 2)")


@then("the Save button is still visible in the sticky bottom bar")
def save_button_sticky(world: World) -> None:
    expect(_new_listing(world).submit_button).to_be_in_viewport()
