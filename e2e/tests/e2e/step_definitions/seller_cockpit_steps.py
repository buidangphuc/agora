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
from pytest_bdd import given, parsers, then, when

from src.constants import PageName, timeouts
from src.models import Listing, User
from src.pages import (
    SellerAnalyticsPage,
    SellerEditListingPage,
    SellerListingsPage,
    SellerNewListingPage,
    SellerOrderDetailPage,
    SellerOrdersPage,
    SellerShopPage,
    SellerWalletPage,
)
from src.utils import data as fake
from tests.e2e.flows import seed_listing, settle_seeded_order_to_seller
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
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


def _analytics(world: World) -> SellerAnalyticsPage:
    return world.get_page(PageName.SELLER_ANALYTICS)  # type: ignore[return-value]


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


@when("the seller opens the seller wallet page")
def open_wallet(world: World) -> None:
    world.page.set_viewport_size(DESKTOP)
    world.navigate_to(PageName.SELLER_WALLET)
    expect(
        _wallet(world).balance_label.or_(
            _wallet(world).page.get_by_text("Không tải được số dư ví.")
        )
    ).to_be_visible(timeout=timeouts.NAVIGATION)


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
@when("the seller opens their listings")
def open_my_listings(world: World) -> None:
    world.page.set_viewport_size(DESKTOP)
    world.navigate_to(PageName.SELLER_LISTINGS)


@when("the seller starts deleting the listing")
def start_delete(world: World) -> None:
    title = world.state.listing.title  # type: ignore[union-attr]
    page = _workplace(world)
    page.wait_until_interactive(page.delete_button(title))
    page.delete_button(title).click()


@when("the seller confirms the deletion")
def confirm_deletion(world: World) -> None:
    _workplace(world).confirm_delete.click()


@then("the success toast appears and the listing row is gone")
def delete_succeeded(world: World) -> None:
    page = _workplace(world)
    title = world.state.listing.title  # type: ignore[union-attr]
    expect(page.toast("Đã xoá sản phẩm")).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.product_row(title)).to_have_count(0, timeout=timeouts.NAVIGATION)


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


@given("another seller owns a listing")
def another_seller_owns_listing(world: World) -> None:
    from config.settings import get_settings

    seller = world.state.seeded_seller
    assert seller, "scenario must be tagged @needsSeller"
    username = fake.unique_username("seller")
    token = world.service_factory.auth.register(username, get_settings().seed_password, "seller")
    other = User(
        username=username, password=get_settings().seed_password, role="seller", token=token
    )
    listing = Listing(
        title=f"[E2E] Foreign {fake.listing_title('Laptop')}", category_id="cat-laptop"
    )
    seed_listing(world, listing, other)
    # Back to the seeded seller for the rest of the scenario.
    world.service_factory.set_token(seller.token)


@when("the seller opens that listing's edit page")
def open_foreign_edit(world: World) -> None:
    listing = world.state.listing
    page: SellerEditListingPage = world.navigate_to(  # type: ignore[assignment]
        PageName.SELLER_EDIT_LISTING, listing_id=listing.listing_id  # type: ignore[union-attr]
    )
    world.set_current_page(page)


@then("a 403 result with a link back to the seller area is shown and the form is not rendered")
def foreign_edit_refused(world: World) -> None:
    page: SellerEditListingPage = world.get_page(PageName.SELLER_EDIT_LISTING)  # type: ignore[assignment]
    expect(page.forbidden_result).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.back_to_seller_link).to_have_attribute("href", "/seller")
    expect(page.title_input).to_have_count(0)


# ── Magic Listing ────────────────────────────────────────────────────────
@when("the seller applies all AI suggestions")
def apply_all_suggestions(world: World) -> None:
    _new_listing(world).magic_apply_all.click()


# ── Orders ───────────────────────────────────────────────────────────────


@then(parsers.parse('the URL contains "{fragment}"'))
def url_contains(world: World, fragment: str) -> None:
    expect(world.page).to_have_url(
        re.compile(f".*{re.escape(fragment)}.*"), timeout=timeouts.NAVIGATION
    )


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


@then("the detail shows the recipient and the item of that order")
def detail_shows_real_order(world: World) -> None:
    slip = _detail(world).packing_slip
    expect(slip).to_contain_text("Nguyen Van A")
    expect(slip).to_contain_text(world.state.listing.title)  # type: ignore[union-attr]
    expect(slip).not_to_contain_text("iPhone 15 Pro Max")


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
@when(parsers.parse('the seller selects the "{label}" range tab'))
def select_range_tab(world: World, label: str) -> None:
    _analytics(world).range_tab(label).click()


@then(parsers.parse('the "{label}" range tab is current'))
def range_tab_current(world: World, label: str) -> None:
    expect(_analytics(world).active_range_tab).to_have_text(label, timeout=timeouts.NAVIGATION)


@then("the revenue table and totals of the selected range are shown")
def revenue_table_and_totals(world: World) -> None:
    page = _analytics(world)
    expect(page.revenue_table.or_(world.page.get_by_text("Chưa có dữ liệu")).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(page.kpi_row.or_(world.page.get_by_text("Chưa có dữ liệu phễu")).first).to_be_visible()


# ── Wallet ───────────────────────────────────────────────────────────────
@given("the buyer has paid the seeded order to the seller")
def buyer_paid_seeded_order(world: World) -> None:
    # A settled payment credits the order's seller in the wallet ledger, which is
    # what makes the payout button usable; wait for the credit before the UI reads it.
    settle_seeded_order_to_seller(world)


# ── Shop profile ─────────────────────────────────────────────────────────
def _open_shop_form(world: World) -> SellerShopPage:
    """Open /seller/shop and wait for hydration: a fill or save before it is lost."""
    world.page.set_viewport_size(DESKTOP)
    page: SellerShopPage = world.navigate_to(PageName.SELLER_SHOP)  # type: ignore[assignment]
    expect(page.name_input).to_be_visible(timeout=timeouts.NAVIGATION)
    page.wait_until_interactive(page.save_button)
    return page


@when(parsers.parse('the seller saves the shop name "{name}"'))
def save_shop_name(world: World, name: str) -> None:
    page = _open_shop_form(world)
    page.name_input.fill(name)
    page.save_button.click()
    world.state.extra["saved_shop_name"] = name


@then("a success toast confirms the shop name")
def shop_name_toast(world: World) -> None:
    expect(_shop(world).saved_toast).to_be_visible(timeout=timeouts.NAVIGATION)


@then(parsers.parse('the public shop page shows "{name}"'))
def public_shop_shows_name(world: World, name: str) -> None:
    seller = world.state.seeded_seller
    assert seller and seller.token
    world.navigate_to(PageName.SHOP_PROFILE, shop_id=_principal_id(seller.token))
    expect(world.page.locator("h1").first).to_have_text(name, timeout=timeouts.NAVIGATION)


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
