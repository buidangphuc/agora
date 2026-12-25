"""Helpers for order-unpaid-expiry (initiative q10-order-lifecycle).

Online/COD placement through the gateway and GetOrder reads of the lifecycle fields.
Reuses ``oic_order_support`` for actors, listings, carts and the raw gateway client.
"""

from __future__ import annotations

from tests.e2e.support import oic_order_support as s

# Overlay (e2e/compose/standing.yaml): PAYMENT_DEADLINE=45s,
# PAYMENT_REMINDER_BEFORE=30s, LIFECYCLE_SWEEP_INTERVAL=2s.
DEADLINE_S = 45.0
SWEEP_S = 2.0
EXPIRY_WAIT_S = DEADLINE_S + 3 * SWEEP_S + 20


def place(w: s.OicWorld, buyer: s.Actor, listing: str, qty: int, method: str) -> str:
    """One-listing checkout with an explicit payment method; returns the order id."""
    s.post(w, buyer, s.CART, "ClearCart", {})
    s.ensure_address(w, buyer)
    s.add_to_cart(w, buyer, listing, qty)
    resp = s.post(w, buyer, s.ORDER, "CreateOrder", {"paymentMethod": method})
    orders = s.ok(resp).get("orders", [])
    assert len(orders) == 1, orders
    return orders[0]["id"]


def cancel_reason(w: s.OicWorld, actor: s.Actor, order_id: str) -> str:
    return s.get_order(w, actor, order_id).get("cancelReason", "")


def wait_cancelled(w: s.OicWorld, actor: s.Actor, order_id: str, timeout: float) -> None:
    s.wait_status(w, actor, order_id, s.CANCELLED, timeout=timeout)


def ts(value: str | None) -> float:
    """Epoch seconds of a protojson Timestamp ('' / None -> 0)."""
    import re
    from datetime import datetime

    if not value:
        return 0.0
    v = re.sub(r"(\.\d{6})\d+", r"\1", value.replace("Z", "+00:00"))
    return datetime.fromisoformat(v).timestamp()


def ship(w: s.OicWorld, order_id: str, seller: s.Actor) -> None:
    s.ok(s.post(w, seller, s.ORDER, "UpdateOrderStatus", {"id": order_id, "status": s.SHIPPED}))
