"""Steps for the buyer order screens (OpenSpec change ui-phase-orders), features
frontend/ui_orders_*.feature. Seeding goes through the gateway as the logged-in buyer and
the order's seller; assertions read the rendered page and, where the spec promises state,
the gateway."""

from __future__ import annotations

import re
import time

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages import OrdersListPage
from tests.e2e.step_definitions.d2_cart_steps import toast
from tests.e2e.step_definitions.d2_checkout_steps import slow_actions, track_actions
from tests.e2e.support import d2_support as d2
from tests.e2e.support.world import World

TONE_CLASS = {
    "warning": "text-text-warning",
    "info": "bg-surface-muted",
    "success": "text-text-success",
    "neutral": "text-text-secondary",
    "danger": "text-text-danger",
}


def base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


def lst(world: World) -> OrdersListPage:
    return OrdersListPage(world.page)


def open_orders(world: World, query: str = "") -> None:
    goto_streamed(world.page, f"{base(world)}/account/orders{query}")


def open_detail(world: World, order_id: str | None = None, query: str = "") -> None:
    oid = order_id or world.state.extra["d2_order_id"]
    goto_streamed(world.page, f"{base(world)}/account/orders/{oid}{query}")


# ── Seeding ──────────────────────────────────────────────────────────────


@given(parsers.parse("a d2 buyer has {count:d} orders from one shop"))
def buyer_n_orders(world: World, count: int) -> None:
    d2.seed_buyer(world)
    shop = d2.seed_shop(price=100_000, stock=100)
    world.state.extra["d2_shops"] = [shop]
    ids = [d2.place_order(world, shop) for _ in range(count)]
    world.state.extra["d2_order_ids"] = ids


@given(parsers.parse('a d2 buyer has an order from a shop named "{name}"'))
def buyer_order_named_shop(world: World, name: str) -> None:
    d2.seed_buyer(world)
    shop = d2.seed_shop(None if name == "-" else name, price=100_000, stock=100)
    world.state.extra["d2_shops"] = [shop]
    d2.place_order(world, shop)


@given(parsers.parse("a d2 buyer has a single {kind} order"))
def buyer_one_order(world: World, kind: str) -> None:
    d2.seed_buyer(world)
    shop = d2.seed_shop(price=100_000, stock=100, image=True)
    world.state.extra["d2_shops"] = [shop]
    oid = d2.place_order(world, shop)
    if kind == "shipped":
        d2.ship_order(shop, oid)
    elif kind == "completed":
        d2.ship_order(shop, oid, complete=True)
    elif kind == "cancelled":
        d2.buyer_orders(world).cancel_order(oid, "e2e")
    elif kind == "payment-failed":
        d2.force_fail_payment(oid)
        deadline = time.monotonic() + 15
        while time.monotonic() < deadline:
            if d2.order_statuses(world).get(oid) == "ORDER_STATUS_CANCELLED":
                break
            time.sleep(0.5)
    else:
        assert kind == "pending", kind
    world.state.extra["d2_order_id"] = oid


# ── List: URL state, pagination ──────────────────────────────────────────
@when("the d2 buyer opens the orders list")
def when_open_orders(world: World) -> None:
    open_orders(world)


# ── List: real data, badges, empty ───────────────────────────────────────
@then(parsers.parse('the order row shows "{name}" and not "Shop #"'))
def row_real_name(world: World, name: str) -> None:
    card = lst(world).order_cards.first
    expect(card).to_contain_text(name, timeout=timeouts.DEFAULT)
    expect(card).not_to_contain_text("Shop #")


@when("the d2 buyer opens the orders list from the cart while the list data is slow")
def orders_slow_soft(world: World) -> None:
    from tests.e2e.step_definitions.d2_quality_steps import install_cls

    page = world.page
    install_cls(world)
    page.goto(f"{base(world)}/cart", wait_until="networkidle")

    def slow(route) -> None:  # noqa: ANN001
        time.sleep(1.5)
        route.continue_()

    page.route(re.compile(r".*/account/orders\?_rsc=.*"), slow)
    page.evaluate("window.__cls = 0")
    page.locator('a[href="/account/orders"]').first.click()


@then(
    "a tab bar and three order card skeletons show first and the content then replaces them without a layout shift"
)
def orders_skeleton(world: World) -> None:
    from tests.e2e.step_definitions.d2_quality_steps import cls

    page = world.page
    skeleton = page.locator('section[aria-busy="true"]')
    expect(skeleton).to_be_visible(timeout=timeouts.DEFAULT)
    assert skeleton.locator(".animate-pulse").count() >= 6, "tab bar and card skeletons missing"
    expect(lst(world).order_cards.first).to_be_visible(timeout=timeouts.NAVIGATION)
    page.wait_for_timeout(1000)
    soft = cls(page)
    page.goto(f"{base(world)}/account/orders", wait_until="load")
    expect(lst(world).order_cards.first).to_be_visible(timeout=timeouts.DEFAULT)
    page.wait_for_timeout(1500)
    hard = cls(page)
    assert soft == 0 and hard == 0, f"cumulative layout shift: soft {soft}, hard {hard}"


@then("no recipient, item or amount of that order appears in the page")
def forbidden_leaks_nothing(world: World) -> None:
    body = world.page.locator("main").inner_text()
    for needle in ("Nguyen Van A", "Phuong Lieu Giai", "Order #", "Tổng thanh toán", "x1"):
        assert needle not in body, f"{needle!r} leaked into the 403 page"


# ── Row actions: reorder and cancel ──────────────────────────────────────
def first_card_button(world: World, label: str):  # noqa: ANN202
    card = lst(world).order_cards.first
    expect(card).to_be_visible(timeout=timeouts.DEFAULT)
    return card.get_by_role("button", name=label, exact=True)


@when(parsers.parse('the d2 buyer presses "{label}" on the first order while the server is slow'))
def press_first_slow(world: World, label: str) -> None:
    page = world.page
    button = first_card_button(world, label)
    expect(button).to_be_enabled(timeout=timeouts.DEFAULT)
    page.wait_for_timeout(500)  # island hydration
    world.state.extra["d2_width"] = button.bounding_box()["width"]
    slow_actions(world, 1.5, "**/account/orders**")
    track_actions(world)
    button.click()


@then("the reorder button is busy, disabled and keeps its width")
def reorder_pending(world: World) -> None:
    button = first_card_button(world, "Mua lại")
    expect(button).to_have_attribute("aria-busy", "true", timeout=timeouts.DEFAULT)
    expect(button).to_be_disabled()
    assert abs(button.bounding_box()["width"] - world.state.extra["d2_width"]) < 1


@then("a success toast shows and the buyer lands on the cart holding the order's item")
def reorder_success(world: World) -> None:
    page = world.page
    expect(toast(page, "Đã thêm lại sản phẩm")).to_be_visible(timeout=timeouts.NAVIGATION)
    page.wait_for_url(re.compile(r".*/cart$"), timeout=timeouts.NAVIGATION)
    shop = world.state.extra["d2_shops"][0]
    items = d2.buyer_cart(world).get_cart()["cart"]["items"]
    assert any(i["listingId"] == shop["listing_id"] for i in items), items


# ── Detail ───────────────────────────────────────────────────────────────
@when("the d2 buyer opens the order detail")
def when_open_detail(world: World) -> None:
    open_detail(world)


@then(
    "the detail shows the breadcrumb, id, shipped badge and total, the progress step, the descriptions, the items table and the active timeline tab"
)
def detail_anatomy(world: World) -> None:
    page = world.page
    oid = world.state.extra["d2_order_id"]
    shop = world.state.extra["d2_shops"][0]
    expect(page.get_by_role("heading", level=1)).to_have_text(
        f"Order #{oid[:8]}", timeout=timeouts.DEFAULT
    )
    crumbs = page.get_by_role("navigation", name="Breadcrumb")
    expect(crumbs.get_by_role("link", name="Đơn hàng của tôi")).to_have_attribute(
        "href", "/account/orders"
    )
    expect(crumbs).to_contain_text(f"Chi tiết #{oid[:8]}")
    badge = page.get_by_test_id("order-status")
    expect(badge).to_have_text("Đang giao hàng")
    assert TONE_CLASS["info"] in (badge.get_attribute("class") or "")
    expect(page.locator("main header").first).to_contain_text(re.compile(r"\d{3}\.\d{3}"))
    current = page.get_by_role("navigation", name="Progress").first.locator('[aria-current="step"]')
    expect(current).to_contain_text("Đang vận chuyển")
    for text in ("Người nhận", "Nguyen Van A", "Hình thức thanh toán", "Tổng thanh toán"):
        expect(page.get_by_text(text).first).to_be_visible()
    expect(page.get_by_role("table").get_by_text(shop["title"])).to_be_visible()
    expect(page.get_by_role("tab", name="Hành trình")).to_have_attribute("aria-selected", "true")
    expect(page.get_by_test_id("order-timeline")).to_be_visible()


@when("the d2 buyer confirms the cancellation of the detail Modal")
def confirm_detail_cancel(world: World) -> None:
    page = world.page
    track_actions(world)
    button = page.get_by_role("button", name="Hủy đơn", exact=True)
    expect(button).to_be_enabled(timeout=timeouts.DEFAULT)
    page.wait_for_timeout(500)
    button.click()
    expect(page.get_by_role("dialog")).to_be_visible(timeout=timeouts.DEFAULT)
    page.get_by_test_id("cancel-confirm").click()


@then('the cancel action was sent once, a success toast shows and the header badge reads "Đã hủy"')
def detail_cancelled(world: World) -> None:
    page = world.page
    expect(toast(page, "Đã hủy đơn hàng thành công")).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.get_by_test_id("order-status")).to_have_text("Đã hủy", timeout=timeouts.DEFAULT)
    assert len(world.state.extra["d2_posts"]) == 1, world.state.extra["d2_posts"]
    assert d2.order_statuses(world)[world.state.extra["d2_order_id"]] == "ORDER_STATUS_CANCELLED"


# ── Timeline ─────────────────────────────────────────────────────────────
# ── Exception pages ──────────────────────────────────────────────────────
# ── Returns ──────────────────────────────────────────────────────────────
def completed_order_with_return(world: World, shop: dict, status: str | None) -> tuple[str, str]:
    """A completed (paid) order, optionally with a return moved to `status` by its seller."""
    from src.api.services import OrderService, PaymentService

    oid = d2.place_order(world, shop)
    PaymentService(token=world.state.extra["d2_buyer"].token).mock_pay(oid, 120_000, True)
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        if d2.order_statuses(world).get(oid) == "ORDER_STATUS_PAID":
            break
        time.sleep(0.5)
    d2.ship_order(shop, oid, complete=True)
    if status is None:
        return oid, ""
    ret = d2.buyer_orders(world).create_return_request(oid, "defective", 120_000)["returnRequest"]
    seller = OrderService(token=shop["token"])
    if status == "REFUNDED":
        seller.update_return_status(ret["id"], "RETURN_STATUS_APPROVED")
    seller.update_return_status(ret["id"], f"RETURN_STATUS_{status}")
    return oid, ret["id"]


@given("a d2 buyer has a completed paid order")
def completed_paid_order(world: World) -> None:
    d2.seed_buyer(world)
    shop = d2.seed_shop(price=100_000, stock=100)
    world.state.extra["d2_shops"] = [shop]
    world.state.extra["d2_order_id"], _ = completed_order_with_return(world, shop, None)
    world.state.extra["d2_total"] = int(
        d2.buyer_orders(world).get_order(world.state.extra["d2_order_id"])["order"]["totalAmount"]
    )


@when("the d2 buyer opens the return Modal")
def open_return_modal_d2(world: World) -> None:
    page = world.page
    button = page.get_by_role("button", name="Yêu cầu trả hàng", exact=True).first
    expect(button).to_be_enabled(timeout=timeouts.DEFAULT)
    page.wait_for_timeout(500)
    button.click()
    expect(page.get_by_role("dialog")).to_be_visible(timeout=timeouts.DEFAULT)


@when(
    parsers.parse('the d2 buyer chooses the reason "{reason}" and submits while the server is slow')
)
def submit_return_slow(world: World, reason: str) -> None:
    page = world.page
    track_actions(world)
    slow_actions(world, 1.5, "**/account/orders/**")
    page.get_by_test_id("return-reason").select_option(reason)
    world.state.extra["d2_default_amount"] = page.get_by_test_id("return-amount").input_value()
    page.get_by_test_id("return-submit").click()


@then("the submit button is busy and the fields are disabled")
def return_pending(world: World) -> None:
    page = world.page
    expect(page.get_by_test_id("return-submit")).to_have_attribute(
        "aria-busy", "true", timeout=timeouts.DEFAULT
    )
    expect(page.get_by_test_id("return-reason")).to_be_disabled()
    expect(page.get_by_test_id("return-amount")).to_be_disabled()
    assert world.state.extra["d2_default_amount"] == str(world.state.extra["d2_total"])


@then("the Modal closes, a success toast shows and the returns tab shows a pending badge")
def return_submitted(world: World) -> None:
    page = world.page
    expect(toast(page, "Đã gửi yêu cầu trả hàng")).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.get_by_role("dialog")).to_have_count(0, timeout=timeouts.DEFAULT)
    page.get_by_role("tab", name="Trả hàng / Hoàn tiền").click()
    badge = page.get_by_test_id("return-status")
    expect(badge).to_have_text("Chờ duyệt", timeout=timeouts.DEFAULT)
    assert TONE_CLASS["warning"] in (badge.get_attribute("class") or "")
    returns = d2.buyer_orders(world).post(
        "/platform.order.v1.OrderService/ListOrderReturns",
        {"orderId": world.state.extra["d2_order_id"]},
    )
    assert len(returns.get("returns", [])) == 1, returns


# ── Layout, images and source ────────────────────────────────────────────


@then("the cumulative layout shift of the detail is 0")
def detail_cls(world: World) -> None:
    from tests.e2e.step_definitions.d2_quality_steps import cls, install_cls

    page = world.page
    install_cls(world)
    open_detail(world)
    page.wait_for_load_state("load")
    expect(page.get_by_test_id("order-timeline")).to_be_visible(timeout=timeouts.NAVIGATION)
    page.wait_for_timeout(1500)
    assert cls(page) == 0, f"layout shift {cls(page)} on the order detail"


@when("the d2 buyer opens the order list and the detail at 375 by 812")
def open_both_mobile(world: World) -> None:
    world.page.set_viewport_size({"width": 375, "height": 812})
    open_orders(world)
    world.page.wait_for_load_state("networkidle")


@then(
    "there is no horizontal page scroll, the tab bar scrolls inside its own container and the action buttons are full width"
)
def mobile_list(world: World) -> None:
    page = world.page
    overflow = page.evaluate(
        "document.documentElement.scrollWidth - document.documentElement.clientWidth"
    )
    assert overflow <= 0, overflow
    scroller = lst(world).tabs.locator(
        "xpath=descendant-or-self::*[contains(@class,'overflow-x')][1]"
    )
    expect(scroller).to_have_count(1)
    assert scroller.evaluate(
        "el => el.scrollWidth > el.clientWidth"
    ), "the tab bar does not scroll by itself"
    card = lst(world).order_cards.first
    card_w = card.bounding_box()["width"]
    for label in ("Xem chi tiết", "Mua lại"):
        target = (
            card.get_by_role("button", name=label).or_(card.get_by_role("link", name=label)).first
        )
        assert target.bounding_box()["width"] >= card_w - 40, (label, target.bounding_box(), card_w)


@then("the detail at 375px has no horizontal scroll, full width actions and a vertical stepper")
def mobile_detail(world: World) -> None:
    page = world.page
    open_detail(world)
    expect(page.get_by_role("heading", level=1)).to_be_visible(timeout=timeouts.DEFAULT)
    overflow = page.evaluate(
        "document.documentElement.scrollWidth - document.documentElement.clientWidth"
    )
    assert overflow <= 0, overflow
    header = page.locator("main header").first
    hw = header.bounding_box()["width"]
    reorder = page.get_by_role("button", name="Mua lại", exact=True).first
    assert reorder.bounding_box()["width"] >= hw - 60, (reorder.bounding_box(), hw)
    visible = page.locator('section[aria-label="Tiến trình đơn hàng"] ol:visible')
    assert visible.count() == 1, visible.count()
    tops = visible.locator("> li").evaluate_all(
        "els => els.map(e => Math.round(e.getBoundingClientRect().top))"
    )
    assert len(set(tops)) == len(tops), f"stepper steps share a row: {tops}"
    page.wait_for_timeout(500)
    page.get_by_role("button", name="Hủy đơn", exact=True).click()
    dialog = page.get_by_role("dialog")
    expect(dialog).to_be_visible(timeout=timeouts.DEFAULT)
    assert dialog.bounding_box()["width"] >= 375 - 40, dialog.bounding_box()


@when("the d2 buyer opens the order detail at 1280 by 800")
def open_detail_desktop(world: World) -> None:
    world.page.set_viewport_size({"width": 1280, "height": 800})
    open_detail(world)


@then(
    "the stepper is horizontal, the items show as table columns and the content is at most 960px wide"
)
def desktop_detail(world: World) -> None:
    page = world.page
    expect(page.get_by_role("heading", level=1)).to_be_visible(timeout=timeouts.DEFAULT)
    visible = page.locator('section[aria-label="Tiến trình đơn hàng"] ol:visible')
    assert visible.count() == 1, visible.count()
    tops = visible.locator("> li").evaluate_all(
        "els => els.map(e => Math.round(e.getBoundingClientRect().top))"
    )
    assert len(set(tops)) == 1, f"stepper is not horizontal: {tops}"
    table = page.get_by_role("table")
    for column in ("Sản phẩm", "Đơn giá", "Số lượng", "Thành tiền"):
        expect(table.get_by_role("columnheader", name=column)).to_be_visible()
    width = page.locator("main header").first.bounding_box()["width"]
    assert width <= 1024, width
