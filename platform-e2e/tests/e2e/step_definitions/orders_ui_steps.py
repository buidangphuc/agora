"""Steps for frontend/orders_ui.feature (and the order-detail navigation shared with the RMA journey)."""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import PageName, timeouts
from src.models import User
from src.pages import OrderDetailPage, OrdersListPage
from src.utils import data as fake
from src.utils import get_test_data_manager
from tests.e2e.flows import complete_order_as_seller, create_order_via_api, login_via_api
from tests.e2e.support.world import World

SETTINGS = get_settings()


# ── Helpers ──────────────────────────────────────────────────────────────
def _buyer(world: World) -> User:
    return world.state.extra.get("seeded_buyer") or get_test_data_manager().get_user_by_role(
        "buyer"
    )


def _listing_id(world: World) -> str:
    return world.state.listing.listing_id if world.state.listing else "listing_001"


def _place_order(world: World) -> str:
    """Create one order for the buyer and remember it as the scenario's target order."""
    create_order_via_api(world, _buyer(world), _listing_id(world))
    order_id = world.state.order_id
    world.state.extra["target_order_id"] = order_id
    world.state.extra.setdefault("order_ids", []).append(order_id)
    return order_id


def _complete(world: World, order_id: str) -> None:
    """Ship and complete the order as its seller, then act as the buyer again."""
    seller = world.state.seeded_seller or get_test_data_manager().get_user_by_role("seller")
    complete_order_as_seller(world, seller, order_id, restore_token=_buyer(world).token)


def _orders(world: World) -> OrdersListPage:
    return world.get_page(PageName.ACCOUNT_ORDERS)  # type: ignore[return-value]


def _detail(world: World) -> OrderDetailPage:
    return world.get_page(PageName.ORDER_DETAIL)  # type: ignore[return-value]


def _url(world: World, path: str) -> str:
    return f"{world.settings.base_url.rstrip('/')}{path}"


# ── Given: order data ────────────────────────────────────────────────────
@given("the buyer has a delivered order")
def buyer_has_delivered_order(world: World) -> None:
    _complete(world, _place_order(world))


@given("an order belongs to a different buyer")
def order_of_another_buyer(world: World) -> None:
    sf = world.service_factory
    name = fake.unique_username("other_buyer")
    token = sf.auth.register(name, SETTINGS.seed_password, "buyer")
    other = User(username=name, password=SETTINGS.seed_password, role="buyer", token=token)
    create_order_via_api(world, other, _listing_id(world))
    world.state.extra["target_order_id"] = world.state.order_id
    # Back to the signed-in buyer: the other buyer's token must not stay active.
    login_via_api(world, _buyer(world))


# ── When: list ───────────────────────────────────────────────────────────


# ── When: detail ─────────────────────────────────────────────────────────
@when("I open the order detail page")
def open_order_detail_page(world: World) -> None:
    order_id = world.state.extra["target_order_id"]
    world.navigate_to(PageName.ORDER_DETAIL, order_id=order_id)


@when("I open the return Modal")
def open_return_modal(world: World) -> None:
    detail = _detail(world)
    expect(detail.rma_refund_button).to_be_visible(timeout=timeouts.DEFAULT)
    detail.open_rma_modal()
    expect(detail.rma_dialog).to_be_visible(timeout=timeouts.DEFAULT)


@when("I submit the return form without a reason")
def submit_return_without_reason(world: World) -> None:
    _detail(world).rma_confirm_button.click()


@when(parsers.parse('I submit the return form with reason "{reason}"'))
def submit_return_with_reason(world: World, reason: str) -> None:
    _detail(world).submit_rma_request(reason)


# ── Then: list ───────────────────────────────────────────────────────────
# ── Then: detail ─────────────────────────────────────────────────────────
@then("the return form shows the reason error and stays open")
def return_form_shows_reason_error(world: World) -> None:
    detail = _detail(world)
    expect(world.page.get_by_text("Vui lòng chọn lý do trả hàng.")).to_be_visible(
        timeout=timeouts.DEFAULT
    )
    expect(detail.rma_dialog).to_be_visible()


@then("the return section shows the request as pending")
def return_section_shows_pending(world: World) -> None:
    detail = _detail(world)
    expect(detail.rma_dialog).to_have_count(0, timeout=timeouts.DEFAULT)
    detail.tab("Trả hàng / Hoàn tiền").click()
    expect(detail.rma_status).to_have_text("Chờ duyệt", timeout=timeouts.DEFAULT)


@then("the 403 page is shown with a link back to my orders")
def forbidden_page_shown(world: World) -> None:
    detail = _detail(world)
    expect(detail.forbidden_result).to_be_visible(timeout=timeouts.DEFAULT)
    expect(detail.back_to_orders_link).to_have_attribute("href", "/account/orders")


@then("no item of that order is rendered")
def no_order_items_rendered(world: World) -> None:
    expect(world.page.get_by_role("table")).to_have_count(0)
    expect(world.page.get_by_test_id("order-status")).to_have_count(0)


# ── Then: layout / tracking ──────────────────────────────────────────────
@then("the page has no horizontal scroll")
def no_horizontal_scroll(world: World) -> None:
    world.page.wait_for_load_state("networkidle")
    widths = world.page.evaluate(
        "() => ({scroll: document.documentElement.scrollWidth, inner: window.innerWidth})"
    )
    assert widths["scroll"] <= widths["inner"], f"horizontal scroll: {widths}"
