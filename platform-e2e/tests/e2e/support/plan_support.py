"""Put a seller on a subscription plan for seeding past the free plan's limits.

The row is written straight into promotion_db (no wallet funding), so use the gateway's
Subscribe instead when billing is what a scenario tests.
"""

from __future__ import annotations

import uuid

import httpx

from config.settings import get_settings
from tests.e2e.support import flash_hold_support as fh
from tests.e2e.support.oic_order_support import _sub

PLAN_PRO = "plan_pro"
PLAN_PREMIUM = "plan_premium"
FREE_MAX_LISTINGS = 10

_ENTITLEMENTS = "/platform.promotion.v1.SubscriptionService/GetEntitlements"


def set_seller_plan(token: str, plan_id: str = PLAN_PREMIUM) -> None:
    seller_id = _sub(token)
    fh.psql(
        "INSERT INTO seller_subscriptions "
        "(id, seller_id, plan_id, status, current_period_start, current_period_end, auto_renew) "
        f"VALUES ({fh.sql_lit(str(uuid.uuid4()))}, {fh.sql_lit(seller_id)}, "
        f"{fh.sql_lit(plan_id)}, 'active', now(), now() + interval '30 days', false) "
        "ON CONFLICT (seller_id) DO UPDATE SET plan_id = EXCLUDED.plan_id, "
        "status = EXCLUDED.status, current_period_start = EXCLUDED.current_period_start, "
        "current_period_end = EXCLUDED.current_period_end, auto_renew = false"
    )
    resp = httpx.post(
        f"{get_settings().gateway_url}{_ENTITLEMENTS}",
        json={"sellerId": seller_id},
        headers={"Authorization": f"bearer {token}"},
        timeout=45,
    )
    assert resp.status_code == 200, f"GetEntitlements: {resp.status_code} {resp.text[:300]}"
    tier = "PLAN_TIER_PRO" if plan_id == PLAN_PRO else "PLAN_TIER_PREMIUM"
    assert resp.json().get("plan") == tier, f"seller not on {plan_id}: {resp.text[:300]}"
