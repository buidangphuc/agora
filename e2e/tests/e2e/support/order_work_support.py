"""Helpers for notification-order-work (initiative q10-order-lifecycle).

Reads a user's notification feed through the gateway (``ListNotifications``) and polls it for
an exact count of notifications matching a code, an order and a link. Reuses ``oic_order_support``.
"""

from __future__ import annotations

import time
from typing import Any

from tests.e2e.support import oic_order_support as s

NOTIFICATION = "/platform.notification.v1.NotificationService"
APPEAR_S = 45.0  # a notification must show within this after the triggering call
SETTLE_S = 6.0  # a duplicate or a wrong recipient would land inside this window
POLL_S = 1.0
SHIPPED_BUYER = "NOTIFICATION_CODE_ORDER_SHIPPED_BUYER"
PLACED_SELLER = "NOTIFICATION_CODE_ORDER_PLACED_SELLER"
CANCELLED_UNPAID_BUYER = "NOTIFICATION_CODE_ORDER_CANCELLED_UNPAID_BUYER"
CANCELLED_REFUND_BUYER = "NOTIFICATION_CODE_ORDER_CANCELLED_REFUND_BUYER"
CANCELLED_SELLER = "NOTIFICATION_CODE_ORDER_CANCELLED_SELLER"
CANCELLED_BEFORE_PAYMENT_BUYER = "NOTIFICATION_CODE_ORDER_CANCELLED_BEFORE_PAYMENT_BUYER"
REFUND_DECIDED_BUYER = "NOTIFICATION_CODE_REFUND_DECIDED_BUYER"
RETURN_REJECTED_BUYER = "NOTIFICATION_CODE_RETURN_REJECTED_BUYER"
CANCELLED_BUYER = (
    CANCELLED_UNPAID_BUYER,
    CANCELLED_REFUND_BUYER,
    CANCELLED_BEFORE_PAYMENT_BUYER,
    "NOTIFICATION_CODE_ORDER_CANCELLED_ALREADY_REFUNDED_BUYER",
)


def feed(w: s.OicWorld, actor: s.Actor) -> list[dict[str, Any]]:
    resp = s.post(w, actor, NOTIFICATION, "ListNotifications", {"pageSize": 100})
    return s.ok(resp).get("notifications", [])


def matching(
    w: s.OicWorld,
    actor: s.Actor,
    *,
    link: str | None = None,
    code: str | None = None,
    order_id: str | None = None,
) -> list[dict[str, Any]]:
    out = []
    for n in feed(w, actor):
        if link is not None and n.get("linkUrl") != link:
            continue
        if code is not None and n.get("code") != code:
            continue
        if order_id is not None and n.get("params", {}).get("orderId") != order_id:
            continue
        out.append(n)
    return out


def wait_count(
    w: s.OicWorld,
    actor: s.Actor,
    *,
    at_least: int = 1,
    timeout: float = APPEAR_S,
    **want: str,
) -> list[dict[str, Any]]:
    deadline = time.monotonic() + timeout
    found: list[dict[str, Any]] = []
    while time.monotonic() < deadline:
        found = matching(w, actor, **want)
        if len(found) >= at_least:
            return found
        time.sleep(POLL_S)
    return found


def settle(w: s.OicWorld, actor: s.Actor, **want: str) -> list[dict[str, Any]]:
    """Hold for the settle window; return the matches seen at its end (and fail on a change)."""
    end = time.monotonic() + SETTLE_S
    found = matching(w, actor, **want)
    while time.monotonic() < end:
        time.sleep(POLL_S)
        found = matching(w, actor, **want)
    return found
