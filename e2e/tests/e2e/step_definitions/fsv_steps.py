"""Seeded forecast keys, shared by the forecast card and journey scenarios (analytics-forecast-serving).

Black box: keys `fc:v1:seller:<seller>:<listing>` are written to the stack Redis DB 3 with the layout
the nightly job documents; GetDemandForecast is called through the gateway and the response, never the
service internals, is asserted. Every key a scenario seeds is deleted afterwards.
"""

from __future__ import annotations

import json
import time
from dataclasses import dataclass, field
from datetime import date, timedelta

import httpx
import pytest
from pytest_bdd import given

from tests.e2e.flows import fnj_job_flow as job
from tests.e2e.support import oic_order_support as oic
from tests.e2e.support.oic_order_support import Actor, OicWorld

ANALYTICS = "/platform.analytics.v1.AnalyticsQueryService"
START = date(2026, 11, 13)


@dataclass
class Ctx:
    w: OicWorld = field(default_factory=OicWorld)
    seller: Actor | None = None
    other: Actor | None = None
    listing: str = ""
    points: list = field(default_factory=list)
    resp: httpx.Response | None = None
    resps: list = field(default_factory=list)
    keys: set = field(default_factory=set)


@pytest.fixture
def fsv():
    c = Ctx()
    yield c
    if c.keys:
        r = job.Redis()
        try:
            r.delete(*c.keys)
        finally:
            r.close()


def _stored_points() -> list[dict]:
    pts = []
    for i in range(14):
        p10 = float(i % 3)
        pts.append(
            {
                "date": (START + timedelta(days=i)).isoformat(),
                "p10": p10,
                "p50": p10 + 2.0 + (i % 2),
                "p90": p10 + 4.0 + (i % 2) * 2,
            }
        )
    return pts


def _call(
    c: Ctx, actor: Actor | None, seller_id: str, listing: str, horizon: int = 14, client=None
):
    body = {"seller_id": seller_id, "listing_id": listing, "horizon_days": horizon}
    if client is not None:
        hdrs = {"Content-Type": "application/json"}
        if actor:
            hdrs["Authorization"] = f"bearer {actor.token}"
        return client.post(f"{c.w.gateway}{ANALYTICS}/GetDemandForecast", json=body, headers=hdrs)
    return oic.post(c.w, actor, ANALYTICS, "GetDemandForecast", body)


def seed_forecast_key(seller_id: str, listing_id: str) -> str:
    """Write a 14-day key for the pair (used by journeys that need a stored forecast); returns the key."""
    key = f"fc:v1:seller:{seller_id}:{listing_id}"
    raw = json.dumps(
        {
            "seller_id": seller_id,
            "listing_id": listing_id,
            "model_version": "seasonal_naive_v1",
            "generated_at": "2026-11-13T02:45:00Z",
            "is_cold_start": False,
            "daily_forecasts": _stored_points(),
        }
    )
    r = job.Redis()
    try:
        r.call("SET", key, raw, "EX", "900")
    finally:
        r.close()
    return key


def drop_key(key: str) -> None:
    r = job.Redis()
    try:
        r.delete(key)
    finally:
        r.close()


@given("a seller with a paid order line for a listing that has no forecast key")
def paid_line_no_key(fsv: Ctx) -> None:
    from tests.e2e.support import efe_support as e

    w = fsv.w
    fsv.seller = e.seller_with_listings(w, 1)
    fsv.listing = e.listing_id(w, "L1")
    buyer = oic.register(w, "buyer", "buyer")
    oic.post(w, buyer, oic.CART, "ClearCart", {})
    oic.ensure_address(w, buyer)
    oic.add_to_cart(w, buyer, "L1", 1)
    order_id = oic.order_ids(oic.checkout(w, buyer))[0]
    oic.pay_order(w, buyer, order_id)
    oic.wait_status(w, buyer, order_id, oic.PAID)
    deadline = time.monotonic() + 90
    seen = ""
    while time.monotonic() < deadline:
        resp = oic.post(
            w, fsv.seller, ANALYTICS, "GetRevenueBreakdown", {"seller_id": fsv.seller.user_id}
        )
        seen = resp.text
        if resp.status_code == 200 and fsv.listing in seen or "topSkus" in seen:
            return
        time.sleep(3)
    raise AssertionError(f"order_facts never held the paid line of {fsv.listing}: {seen[:300]}")
