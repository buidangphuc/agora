"""Steps for frontend/order_lifecycle_ui.feature (change frontend-order-lifecycle).

Black box: orders are seeded through the gateway by the real buyer and seller, the browser is
logged in as the persona under test, and every outcome is read off the rendered page and,
where the spec promises state, off the gateway. Reuses the d2 seeding helpers.
"""

from __future__ import annotations

import re
from typing import Any

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from tests.e2e.support import d2_support as d2
from tests.e2e.support import order_lifecycle_ui_support as ui
from tests.e2e.support.apps import app_url
from tests.e2e.support.mock_provider_ui import pay_at_mock_provider
from tests.e2e.support.world import World


def base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


def ctx(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("olc", {})


def btoken(world: World) -> str:
    return ctx(world)["buyer_token"]


def oid(world: World) -> str:
    return ctx(world)["order_id"]


def goto(world: World, path: str):
    return goto_streamed(world.page, app_url(world.settings, path))


def start_buyer(world: World) -> None:
    """A buyer (browser logged in) and a seller with one published listing."""
    buyer = d2.seed_buyer(world)
    shop = d2.seed_shop(price=100_000, stock=50)
    ctx(world).update(
        buyer_token=buyer.token, seller_token=shop["token"], listing_id=shop["listing_id"]
    )


# ── Given ────────────────────────────────────────────────────────────────


@given("a lifecycle buyer has an online order whose payment failed")
def failed_payment_order(world: World) -> None:
    start_buyer(world)
    order_id = ui.place(btoken(world), ctx(world)["listing_id"])
    ui.settle_payment(btoken(world), order_id, False)
    ctx(world)["order_id"] = order_id
    assert ui.get_order(btoken(world), order_id).get("status") == "ORDER_STATUS_PENDING"


# ── Opening pages ────────────────────────────────────────────────────────


@when("the lifecycle buyer opens the order list")
def open_list(world: World) -> None:
    goto(world, "/account/orders")


# ── Cancel with a reason ─────────────────────────────────────────────────


@then(parsers.parse('the lifecycle order reads back status "{status}"'))
def reads_status(world: World, status: str) -> None:
    order = ui.wait_order(
        btoken(world), oid(world), lambda o: o.get("status") == status, 15, status
    )
    assert order["status"] == status


# ── Pay page ─────────────────────────────────────────────────────────────
@when(parsers.parse('the lifecycle buyer presses "{label}" on the order'))
def press_link(world: World, label: str) -> None:
    link = world.page.get_by_role("link", name=label).first
    expect(link).to_be_visible(timeout=timeouts.NAVIGATION)
    link.click()
    world.page.wait_for_url(
        re.compile(rf".*/checkout/pay/{oid(world)}"), timeout=timeouts.NAVIGATION
    )


@then("the lifecycle pay page offers to pay the order again")
def pay_page_offers_payment(world: World) -> None:
    page = world.page
    expect(page.get_by_text("Đơn hàng vẫn được giữ đến")).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.get_by_role("button", name="Thanh toán", exact=True)).to_be_enabled()


@when("the lifecycle buyer pays successfully at the mock provider")
def pay_success(world: World) -> None:
    pay_at_mock_provider(world.page, "Thanh toán thành công")
    expect(world.page.get_by_role("heading", name="Thanh toán thành công")).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then(parsers.parse('the lifecycle order list shows the status "{text}"'))
def list_status(world: World, text: str) -> None:
    expect(world.page.get_by_text(text, exact=True).first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
