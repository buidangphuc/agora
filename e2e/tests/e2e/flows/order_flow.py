"""Order, Saga & Logistics flows."""

from __future__ import annotations

from typing import Any

from src.models import User


def create_order_via_api(
    world,
    buyer: User,
    listing_id: str,
    quantity: int = 1,
    variant_id: str = "",
    voucher_code: str = "FREESHIP",
    payment_method: str = "PAYMENT_METHOD_COD",
) -> dict[str, Any]:
    """Execute order creation via Gateway API (COD unless an online method is given)."""
    world.service_factory.set_token(buyer.token)
    try:
        world.service_factory.address.create_address(
            recipient_name="Nguyen Van A",
            phone="0912345678",
            street="29 Lieu Giai",
            is_default=True,
        )
    except Exception:  # noqa: BLE001
        pass

    try:
        world.service_factory.cart.clear_cart()
    except Exception:  # noqa: BLE001
        pass

    try:
        world.service_factory.cart.add_to_cart(listing_id=listing_id, quantity=quantity)
    except Exception:  # noqa: BLE001
        pass

    res = world.service_factory.order.create_order({"paymentMethod": payment_method})
    orders = res.get("orders", [])
    order_id = orders[0].get("id") if orders else res.get("order", {}).get("id", "order_001")
    world.state.order_id = order_id
    world.state.extra["order_id"] = order_id
    world.logger.info(f"Created order {order_id} via API")
    return res


def pay_order_via_api(world, buyer: User, order_id: str, amount: int = 29990000) -> dict[str, Any]:
    """Execute mock payment via Gateway API."""
    world.service_factory.set_token(buyer.token)
    res = world.service_factory.payment.mock_pay(order_id, amount, success=True)
    world.logger.info(f"Paid order {order_id} via MockPay API")
    return res
