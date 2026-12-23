"""Step definitions for Group A: Order Saga, Compensation, MockPay, Shipment, RMA & Refund."""

from __future__ import annotations

import time

from pytest_bdd import given, then, when

from src.utils import get_test_data_manager
from tests.e2e.flows import create_order_via_api, login_via_api
from tests.e2e.support.world import World

_PAID_STATES = (
    "ORDER_STATUS_PAID",
    "PAID",
    "ORDER_STATUS_CONFIRMED",
    "CONFIRMED",
    "ORDER_STATUS_SHIPPED",
    "SHIPPED",
)


def _wait_until_paid(world: World, order_id: str, timeout_s: float = 20.0) -> dict:
    """The order turns PAID when the order service consumes PaymentSettled from Kafka, which lags
    the MockPay response; poll instead of reading the order once."""
    order: dict = {}
    deadline = time.monotonic() + timeout_s
    while time.monotonic() < deadline:
        order = world.service_factory.order.get_order(order_id).get("order", {})
        if order.get("status") in _PAID_STATES:
            break
        time.sleep(0.5)
    return order


@given("a buyer has a pending order")
def buyer_has_pending_order(world: World) -> None:
    buyer = world.state.extra.get("seeded_buyer") or get_test_data_manager().get_user_by_role(
        "buyer"
    )
    login_via_api(world, buyer)
    listing_id = world.state.listing.listing_id if world.state.listing else "listing_001"
    create_order_via_api(world, buyer, listing_id)
    assert world.state.order_id, "Order ID must exist"


@when("the buyer completes the demo payment")
def buyer_completes_demo_payment(world: World) -> None:
    order_id = world.state.order_id
    res = world.service_factory.payment.mock_pay(order_id, 5_000_000, success=True)
    assert res.get("success") or res.get("status") in (
        "PAYMENT_STATUS_PAID",
        "PAID",
    ), "Mock pay must succeed"


@then("the order status becomes PAID")
def verify_order_status_paid(world: World) -> None:
    order_id = world.state.order_id
    order = _wait_until_paid(world, order_id)
    assert order.get("status") in _PAID_STATES, f"order {order_id} is {order.get('status')!r}"


@when("the buyer places the order")
def buyer_places_order(world: World) -> None:
    buyer = world.state.extra.get("seeded_buyer") or get_test_data_manager().get_user_by_role(
        "buyer"
    )
    listing_id = world.state.listing.listing_id if world.state.listing else "listing_001"
    create_order_via_api(world, buyer, listing_id)
