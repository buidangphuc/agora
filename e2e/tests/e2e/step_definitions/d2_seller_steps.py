"""Steps for the seller cockpit (OpenSpec change ui-phase-seller), features
frontend/ui_seller_*.feature. Sellers, listings, buyers and orders are seeded through the
gateway; the browser is logged in as the seller."""

from __future__ import annotations

import re
import time

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages import (
    SellerListingsPage,
    SellerNewListingPage,
    SellerOrderDetailPage,
    SellerWalletPage,
)
from tests.e2e.step_definitions.d2_cart_steps import toast
from tests.e2e.step_definitions.d2_checkout_steps import slow_actions, track_actions
from tests.e2e.support import d2_support as d2
from tests.e2e.support.apps import app_url
from tests.e2e.support.world import World

DESKTOP = {"width": 1280, "height": 800}
PHONE = {"width": 375, "height": 812}


def base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


def go(world: World, path: str, viewport: dict | None = None) -> None:
    world.page.set_viewport_size(viewport or DESKTOP)
    work(world).goto(app_url(world.settings, path))


def work(world: World) -> SellerListingsPage:
    return SellerListingsPage(world.page)


def sdetail(world: World) -> SellerOrderDetailPage:
    return SellerOrderDetailPage(world.page)


def studio(world: World) -> SellerNewListingPage:
    return SellerNewListingPage(world.page)


def seller(world: World) -> dict:
    return world.state.extra["d2_seller"]


def kpi_value(world: World, title: str) -> int:
    """The value of a KPI cell: the last number of its text (titles can carry one too)."""
    cell = work(world).kpi_row.locator(":scope > div", has_text=title)
    if cell.count() == 0:
        return -2
    numbers = re.findall(r"\d+", cell.first.inner_text().replace(".", ""))
    return int(numbers[-1]) if numbers else -1


# ── Seeding ──────────────────────────────────────────────────────────────
@given(parsers.parse("a d2 seller has {count:d} published listings, one with stock {low:d}"))
def seller_with_low_stock(world: World, count: int, low: int) -> None:
    s = d2.seed_seller_session(world, listings=count)
    from src.api.services import ListingService

    ListingService(token=s["token"]).set_stock(s["listings"][0]["id"], low)


@given(parsers.parse("a d2 seller has {count:d} published listings"))
def seller_with_listings(world: World, count: int) -> None:
    d2.seed_seller_session(world, listings=count)


@given("a d2 seller has a listing and a paid order")
def seller_with_order(world: World) -> None:
    s = d2.seed_seller_session(world, listings=1)
    d2.seller_order(world, s)


# ── Workplace ────────────────────────────────────────────────────────────
@when("the d2 seller opens the workplace")
def open_workplace(world: World) -> None:
    go(world, "/seller")
    expect(work(world).sidebar).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the KPI row shows total 3, published 3 and low stock 1 derived from the listings")
def kpi_values(world: World) -> None:
    expect(work(world).kpi_row).to_be_visible(timeout=timeouts.NAVIGATION)
    assert kpi_value(world, "Tổng sản phẩm") == 3
    assert kpi_value(world, "Đang bán") == 3
    assert kpi_value(world, "Sắp hết hàng") == 1


# ── Table list: pagination, links ────────────────────────────────────────
@when("the d2 seller activates the title link of the first product row")
def click_row_link(world: World) -> None:
    link = world.page.locator("tbody tr").first.locator('a[href*="/listing/"]').first
    world.state.extra["d2_row_href"] = link.get_attribute("href")
    link.click()


@then("the browser opens the public listing page of that product")
def row_link_target(world: World) -> None:
    href = world.state.extra["d2_row_href"]
    world.page.wait_for_url(re.compile(rf".*{re.escape(href)}$"), timeout=timeouts.NAVIGATION)
    assert re.fullmatch(rf"{re.escape(base(world))}/listing/[0-9a-f-]{{36}}", href), href


# ── Delete Modal ─────────────────────────────────────────────────────────
@when("the d2 seller confirms the deletion")
def confirm_delete(world: World) -> None:
    work(world).confirm_delete.click()


# ── Listing studio ───────────────────────────────────────────────────────
@when("the d2 seller opens the new listing studio")
def open_studio(world: World) -> None:
    go(world, "/seller/new")
    page = studio(world)
    expect(page.title_input).to_be_visible(timeout=timeouts.DEFAULT)
    page.wait_until_interactive(page.submit_button)


def fill_valid_listing(world: World, title: str) -> None:
    page = studio(world)
    page.title_input.fill(title)
    page.category_select.select_option("cat-electronics")
    page.price_input.fill("250000")
    page.stock_input.fill("7")


@when("the d2 seller creates a listing with valid data")
def create_valid(world: World) -> None:
    page = studio(world)
    title = f"[E2E][d2] created listing {int(time.time())}"
    world.state.extra["d2_new_title"] = title
    fill_valid_listing(world, title)
    page.submit_button.click()


@then("a success state offers a list link and the new listing appears on the seller list")
def created_listed(world: World) -> None:
    page = world.page
    expect(studio(world).success_result).to_be_visible(timeout=timeouts.NAVIGATION)
    link = page.get_by_role("link", name="Xem danh sách")
    expect(link).to_have_attribute("href", "/seller")
    link.click()
    page.wait_for_url(re.compile(r".*/seller$"), timeout=timeouts.NAVIGATION)
    expect(work(world).product_row(world.state.extra["d2_new_title"]).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


# ── Seller orders ────────────────────────────────────────────────────────
@when("the d2 seller opens the detail of their order")
def open_order_detail(world: World) -> None:
    go(world, f"/seller/orders/{world.state.extra['d2_order_id']}")
    expect(sdetail(world).packing_slip).to_be_visible(timeout=timeouts.NAVIGATION)


@when("the d2 seller confirms the handover while the server is slow")
def handover_slow(world: World) -> None:
    page = sdetail(world)
    page.wait_until_interactive(page.ship_button)
    page.ship_button.click()
    expect(page.confirm_dialog).to_be_visible(timeout=timeouts.DEFAULT)
    track_actions(world)
    slow_actions(world, 1.5, "**/seller/orders/**")
    page.confirm_ship.click()


@then(
    "the confirm button is pending then disabled, a success toast appears and the tag and stepper show shipped"
)
def handover_feedback(world: World) -> None:
    page = sdetail(world)
    expect(page.confirm_ship).to_have_attribute("aria-busy", "true", timeout=timeouts.DEFAULT)
    expect(page.confirm_ship).to_be_disabled()
    expect(page.shipped_toast).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.current_step).to_contain_text("Đang giao", timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_text("Đang giao hàng").first).to_be_visible()
    assert len(world.state.extra["d2_posts"]) == 1


@when("the d2 seller confirms the handover")
def handover(world: World) -> None:
    page = sdetail(world)
    page.wait_until_interactive(page.ship_button)
    page.ship_button.click()
    expect(page.confirm_dialog).to_be_visible(timeout=timeouts.DEFAULT)
    page.confirm_ship.click()


# ── Wallet, plans, bundles ───────────────────────────────────────────────
@given("a d2 seller has a settled order and a positive wallet balance")
def seller_with_balance(world: World) -> None:
    from src.api.services import PaymentService
    from tests.e2e.flows.kyc_flow import verify_seller
    from tests.e2e.support import plp_stack as stack

    window = stack.require_hold_wait()  # fails fast unless the short-window overlay is active
    s = d2.seed_seller_session(world, listings=1)
    verify_seller(s["token"])
    order_id = d2.seller_order(world, s)
    PaymentService(token=world.state.extra["d2_buyer_token"]).mock_pay(order_id, 120_000, True)
    pay = PaymentService(token=s["token"])
    deadline = time.monotonic() + 25
    while time.monotonic() < deadline:
        if int(pay.wallet_balance() or 0) > 0:
            break
        time.sleep(0.5)
    else:
        raise AssertionError("the paid order never credited the seller's wallet")
    # proceeds inside the refund window cannot be paid out: wait the window out
    time.sleep(window + 5)


@when("the d2 seller opens the wallet")
def open_wallet(world: World) -> None:
    go(world, "/seller/wallet")
    expect(world.page.get_by_text("Số dư khả dụng", exact=True).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@when("the d2 seller activates payout and confirms while the server is slow")
def payout_slow(world: World) -> None:
    page = world.page
    button = page.get_by_role("button", name="Rút tiền", exact=True)
    expect(button).to_be_enabled(timeout=timeouts.DEFAULT)
    page.wait_for_timeout(500)
    world.state.extra["d2_balance_before"] = page.locator("main").inner_text()
    button.click()
    expect(page.get_by_role("dialog")).to_be_visible(timeout=timeouts.DEFAULT)
    SellerWalletPage(page).fill_bank_details()
    slow_actions(world, 1.5, "**/seller/wallet**")
    page.get_by_role("dialog").get_by_role("button", name="Xác nhận rút tiền").click()


@then(
    "the confirm button is pending then disabled, a success toast appears and the balance and ledger refresh"
)
def payout_feedback(world: World) -> None:
    page = world.page
    confirm = page.get_by_role("dialog").get_by_role("button", name="Xác nhận rút tiền")
    expect(confirm).to_have_attribute("aria-busy", "true", timeout=timeouts.DEFAULT)
    expect(confirm).to_be_disabled()
    expect(toast(page, "Đã tạo lệnh rút tiền")).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.get_by_role("dialog")).to_have_count(0, timeout=timeouts.DEFAULT)
    expect(page.get_by_role("button", name="Rút tiền", exact=True)).to_be_disabled(
        timeout=timeouts.NAVIGATION
    )
    assert world.state.extra["d2_balance_before"] != page.locator("main").inner_text()


@when("the d2 seller opens the bundles page")
def open_bundles(world: World) -> None:
    go(world, "/seller/bundles")
    expect(world.page.get_by_text("Tạo combo mới")).to_be_visible(timeout=timeouts.NAVIGATION)
    world.page.wait_for_timeout(500)


@when(
    parsers.parse(
        'the d2 seller submits a bundle "{title}" priced {price:d} with {count:d} selected products'
    )
)
def submit_bundle(world: World, title: str, price: int, count: int) -> None:
    page = world.page
    world.state.extra["d2_bundle_title"] = title
    page.get_by_label("Tên combo").fill(title)
    page.get_by_label("Giá combo (₫)").fill(str(price))
    for item in seller(world)["listings"][:count]:
        page.get_by_label(item["title"]).check()
    page.get_by_role("button", name="Tạo combo").click()


@then("a success toast appears, the form resets and the bundle is listed")
def bundle_created(world: World) -> None:
    page = world.page
    expect(toast(page, "Đã tạo combo")).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.get_by_label("Tên combo")).to_have_value("", timeout=timeouts.DEFAULT)
    expect(
        page.get_by_role("table", name="Combo hiện có").get_by_text(
            world.state.extra["d2_bundle_title"]
        )
    ).to_be_visible(timeout=timeouts.NAVIGATION)


# ── Layout shift, images, tracking ───────────────────────────────────────
@when("the d2 seller opens the workplace from the wallet page while the data is slow")
def workplace_slow_soft(world: World) -> None:
    from tests.e2e.step_definitions.d2_quality_steps import install_cls

    page = world.page
    install_cls(world)
    go(world, "/seller/wallet")
    page.wait_for_load_state("networkidle")

    def slow(route) -> None:  # noqa: ANN001
        time.sleep(1.5)
        route.continue_()

    page.route(re.compile(r".*/seller\?_rsc=.*"), slow)
    page.evaluate("window.__cls = 0")
    page.get_by_role("navigation", name="Kênh người bán").locator('a[href="/seller"]').first.click()


@then(
    "a skeleton with the KPI row and table rows shows first and the page then replaces it without a layout shift"
)
def seller_skeleton(world: World) -> None:
    from tests.e2e.step_definitions.d2_quality_steps import cls

    page = world.page
    expect(page.get_by_test_id("seller-skeleton")).to_be_visible(timeout=timeouts.DEFAULT)
    expect(work(world).kpi_row).to_be_visible(timeout=timeouts.NAVIGATION)
    page.wait_for_timeout(1000)
    soft = cls(page)
    goto_streamed(page, app_url(world.settings, "/seller"), "load")
    expect(work(world).kpi_row).to_be_visible(timeout=timeouts.DEFAULT)
    page.wait_for_timeout(1500)
    hard = cls(page)
    assert soft == 0 and hard == 0, f"cumulative layout shift: soft {soft}, hard {hard}"


@given("a d2 seller has a listing and a buyer views it in the browser")
def seller_listing_buyer_views(world: World) -> None:
    s = d2.seed_seller_session(world, listings=1)
    world.state.extra["d2_listing_id"] = s["listings"][0]["id"]
    # the buyer's browser session (the seller's cookie is replaced)
    d2.seed_buyer(world)


@when("the buyer opens the listing page and adds the product to the cart")
def buyer_views_and_adds(world: World) -> None:
    page = world.page
    page.goto(
        f"{base(world)}/listing/{world.state.extra['d2_listing_id']}", wait_until="domcontentloaded"
    )
    page.wait_for_load_state("networkidle")
    add = page.get_by_role("button", name=re.compile("Thêm vào giỏ")).first
    expect(add).to_be_enabled(timeout=timeouts.DEFAULT)
    page.wait_for_timeout(500)
    add.click()
    expect(page.get_by_role("status").filter(has_text=re.compile("giỏ", re.I)).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then(
    "the page emitted view and add to cart events for that listing and the seller funnel counts the view"
)
def events_and_funnel(world: World) -> None:
    page = world.page
    listing_id = world.state.extra["d2_listing_id"]
    events = page.evaluate(
        "() => (window.dataLayer || []).map(e => ({event: e.event, blob: JSON.stringify(e)}))"
    )
    names = {e["event"] for e in events if listing_id in e["blob"]}
    assert "view_item" in names, names
    assert "add_to_cart" in names, names
    s = seller(world)
    world.service_factory.set_token(s["token"])
    deadline = time.time() + 90
    views = 0
    while time.time() < deadline:
        resp = world.service_factory.analytics.funnel_response(s["seller_id"])
        assert resp.status_code == 200, resp.text
        views = int(resp.json().get("views", 0))
        if views >= 1:
            break
        time.sleep(2)
    assert views >= 1, "the seller funnel never counted the buyer's view"
