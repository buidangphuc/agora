"""Put a seller on a paid plan through the gateway: a sale funds the wallet, then Subscribe charges it."""

from __future__ import annotations

from tests.e2e.support import oic_order_support as s
from tests.e2e.support import plp_support as p

PLAN_PRO = "plan_pro"
FREE_MAX_LISTINGS = 10

_SUBSCRIPTION = "/platform.promotion.v1.SubscriptionService"
_SALE = 500_000


def set_seller_plan(token: str, plan_id: str = PLAN_PRO) -> None:
    """The sale adds one listing to the shop; a plan fee may use its money while it is held."""
    w = s.OicWorld()
    seller = s.Actor("plan-seller", token, "seller", s._sub(token))
    w.actors["seller"] = seller
    p.seller_with_listing(w, _SALE, "plan-fund")
    p.place_and_pay(w, p.buyer(w, "plan-fund-buyer"), "plan-fund")
    p.wait_rows(w, seller, p.SETTLEMENT, _SALE, 1)
    s.ok(s.post(w, seller, _SUBSCRIPTION, "Subscribe", {"planId": plan_id}))
    got = s.ok(s.post(w, seller, _SUBSCRIPTION, "GetEntitlements", {"sellerId": seller.user_id}))
    assert got.get("plan") == "PLAN_TIER_PRO", f"seller not on {plan_id}: {got}"
