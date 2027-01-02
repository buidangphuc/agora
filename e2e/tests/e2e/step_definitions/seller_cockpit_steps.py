"""Seller cockpit steps (OpenSpec change `ui-phase-seller`).

Listing studio, Magic Listing assist, order detail and the 375px layout.

Every step is driven through the page objects in `src/pages/seller_*.py`; seed
state comes from the `needsSeller` / `needsListing` / `needsOrder` tags.
"""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import PageName, timeouts
from src.pages import (
    SellerNewListingPage,
    SellerOrderDetailPage,
    SellerOrdersPage,
)
from tests.e2e.support.apps import app_url
from tests.e2e.support.world import World

DESKTOP = {"width": 1280, "height": 720}
PHONE = {"width": 375, "height": 812}


def _new_listing(world: World) -> SellerNewListingPage:
    return world.get_page(PageName.SELLER_NEW_LISTING)  # type: ignore[return-value]


def _orders(world: World) -> SellerOrdersPage:
    return world.get_page(PageName.SELLER_ORDERS)  # type: ignore[return-value]


def _detail(world: World) -> SellerOrderDetailPage:
    return world.get_page(PageName.SELLER_ORDER_DETAIL)  # type: ignore[return-value]


def _no_horizontal_scroll(world: World) -> bool:
    return bool(
        world.page.evaluate(
            "document.documentElement.scrollWidth <= document.documentElement.clientWidth"
        )
    )


# ── Listing studio ───────────────────────────────────────────────────────
@then("a success toast confirms the save")
def save_toast(world: World) -> None:
    expect(_new_listing(world).saved_toast).to_be_visible(timeout=timeouts.NAVIGATION)


@then("a success state offers a link to the seller's listings")
def create_success_state(world: World) -> None:
    page = _new_listing(world)
    expect(page.success_result).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_role("link", name="Xem danh sách")).to_have_attribute(
        "href", "/seller/products"
    )


# ── Magic Listing ────────────────────────────────────────────────────────
@when("the seller applies all AI suggestions")
def apply_all_suggestions(world: World) -> None:
    _new_listing(world).magic_apply_all.click()


# ── Orders ───────────────────────────────────────────────────────────────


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


@then("printing the page shows the packing slip and no settlement card")
def print_slip_only(world: World) -> None:
    page = _detail(world)
    expect(page.statement_card).to_be_visible(timeout=timeouts.NAVIGATION)
    world.page.emulate_media(media="print")
    expect(page.packing_slip).to_be_visible()
    expect(page.statement_card).to_be_hidden()
    expect(page.print_button).to_be_hidden()
    world.page.emulate_media(media="screen")


@when("the seller asks to hand the order over from the order list")
def ask_hand_over_in_list(world: World) -> None:
    world.page.set_viewport_size(DESKTOP)
    world.navigate_to(PageName.SELLER_ORDERS)
    button = _orders(world).ship_button(world.state.order_id)
    expect(button).to_be_visible(timeout=timeouts.NAVIGATION)
    _orders(world).wait_until_interactive(button)
    button.click()


@then("a confirmation names the order and the order is not shipped yet")
def confirmation_names_order(world: World) -> None:
    order_id = world.state.order_id
    expect(_orders(world).confirm_dialog).to_contain_text(f"#{order_id[:8]}")
    order = world.service_factory.order.get_order(order_id)["order"]
    assert order["status"] != "ORDER_STATUS_SHIPPED", order["status"]


@when("the seller confirms the hand-over in the list")
def confirm_hand_over_in_list(world: World) -> None:
    _orders(world).confirm_ship.click()


@then("a success toast appears and the row offers no hand-over")
def row_shipped(world: World) -> None:
    expect(_orders(world).shipped_toast).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(_orders(world).ship_button(world.state.order_id)).to_have_count(
        0, timeout=timeouts.NAVIGATION
    )


# ── Responsive 375px ─────────────────────────────────────────────────────
@when(parsers.parse('the seller opens "{path}" at a 375px viewport'))
def open_path_phone(world: World, path: str) -> None:
    world.page.set_viewport_size(PHONE)
    world.page.goto(app_url(world.settings, path), wait_until="networkidle")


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
