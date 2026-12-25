"""Steps for frontend/ui_payment_result.feature (OpenSpec change ui-phase-cart-checkout)."""

from __future__ import annotations

import time

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.api.services import PaymentService
from src.constants import timeouts
from tests.e2e.step_definitions.d2_checkout_steps import slow_actions
from tests.e2e.support import d2_support as d2
from tests.e2e.support.mock_provider_ui import open_mock_provider, outcome_button
from tests.e2e.support.world import World


@given("a d2 buyer has an order awaiting mock payment")
def order_awaiting_payment(world: World) -> None:
    d2.seed_buyer(world)
    shop = d2.seed_shop(price=300000)
    # The pay page offers a payment only to an online-pay order; a COD order shows
    # its COD result (frontend-order-lifecycle, "Payment deadline and retry").
    order_id = d2.place_order(world, shop, payment_method="PAYMENT_METHOD_MOCK_MOMO")
    res = PaymentService(token=world.state.extra["d2_buyer"].token).create_payment(order_id)
    assert (res.get("transaction") or {}).get("id"), res


@when("the buyer opens the d2 payment page for the order")
def open_payment_page(world: World) -> None:
    world.page.goto(
        f"{world.settings.base_url}/checkout/pay/{world.state.extra['d2_order_id']}",
        wait_until="domcontentloaded",
    )


@when("the buyer goes on to the mock provider")
def go_to_provider(world: World) -> None:
    open_mock_provider(world.page)


@when(parsers.parse('the buyer presses "{label}" while the payment server is slow'))
def press_simulator(world: World, label: str) -> None:
    button = outcome_button(world.page, label)
    slow_actions(world, 1.5)
    button.click()


@then("both simulator buttons are disabled while pending")
def both_disabled(world: World) -> None:
    page = world.page
    expect(page.get_by_role("button", name="Thanh toán thành công")).to_be_disabled(
        timeout=timeouts.DEFAULT
    )
    expect(page.get_by_role("button", name="Thanh toán thất bại")).to_be_disabled()


@then("a success result links to the order list and the order status becomes PAID")
def success_and_paid(world: World) -> None:
    page = world.page
    expect(page.get_by_role("heading", name="Thanh toán thành công")).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(page.get_by_role("link", name="Xem đơn hàng")).to_have_attribute(
        "href", "/account/orders"
    )
    deadline = time.monotonic() + 15
    status = ""
    while time.monotonic() < deadline:
        order = d2.buyer_orders(world).get_order(world.state.extra["d2_order_id"])["order"]
        status = order.get("status", "")
        if status == "ORDER_STATUS_PAID":
            break
        time.sleep(0.5)
    assert status == "ORDER_STATUS_PAID", status


@when("the payment step of the order is forced to fail")
def force_fail(world: World) -> None:
    d2.force_fail_payment(world.state.extra["d2_order_id"])
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        order = d2.buyer_orders(world).get_order(world.state.extra["d2_order_id"])["order"]
        if order.get("status") == "ORDER_STATUS_CANCELLED":
            return
        time.sleep(0.5)
    raise AssertionError("the saga never cancelled the order")


@then("the page explains that stock was released and the order was cancelled")
def compensation_explained(world: World) -> None:
    page = world.page
    expect(page.get_by_role("heading", name="Đơn hàng đã bị hủy")).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(page.get_by_text("tồn kho đã được giải phóng", exact=False)).to_be_visible()
    expect(page.get_by_role("link", name="Xem đơn hàng")).to_have_attribute(
        "href", "/account/orders"
    )
