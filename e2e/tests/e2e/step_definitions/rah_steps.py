"""Steps for recs-attribution-hardening (area rah).

Black box through the gateway: beacons via `POST /api/track` (roe_support), orders and payments via
the Connect RPCs (oic_order_support), the report via `GetRecommendationPerformance` as the seeded
admin. Every scenario has its own placement id and model version, so its rows are its own. Purchases
are real paid orders; the warehouse sees them after the order service's OrderPaidEvent is consumed, so the
`Then` steps poll (RAH_POLL_TIMEOUT_S, default 90).
"""

from __future__ import annotations

import os
from dataclasses import dataclass, field

import pytest
from pytest_bdd import then, when

from tests.e2e.support import efe_support as e
from tests.e2e.support import oic_order_support as oic
from tests.e2e.support import roe_support as roe
from tests.e2e.support.oic_order_support import Actor, OicWorld, register

POLL_S = float(os.getenv("RAH_POLL_TIMEOUT_S", "90"))


@dataclass
class Ctx:
    ids: dict = field(default_factory=dict)
    admin: str = ""


@pytest.fixture
def rah():
    c = Ctx()
    c.admin = oic.login_admin(OicWorld()).token
    return c


def _ids(c: Ctx, prefix: str) -> dict:
    c.ids = {
        "placement": roe.unique(f"placement-{prefix}"),
        "model": roe.unique(f"model-{prefix}"),
        "impression": roe.unique("imp"),
        "anon": roe.unique("anon"),
    }
    return c.ids


def _kw(i: dict, placement: str | None = None, model: str | None = None) -> dict:
    return {
        "anonymous_id": i["anon"],
        "impression_id": i["impression"],
        "placement_id": i["placement"] if placement is None else placement,
        "model_version": i["model"] if model is None else model,
    }


def _click_and_pay(c: Ctx) -> None:
    """A buyer sees and clicks a real listing from a recommendation row, then pays an order for it."""
    i = _ids(c, "pay")
    w = OicWorld()
    e.seller_with_listings(w, 1)
    buyer: Actor = register(w, "b1", "buyer")
    listing = e.listing_id(w, "L1")
    roe.post([roe.beacon("impression", listing_id=listing, **_kw(i))], buyer.token)
    roe.post([roe.beacon("click", listing_id=listing, **_kw(i))], buyer.token)
    order_id = oic.place_order(w, buyer, "L1", 1, method=oic.ONLINE)
    oic.pay_order(w, buyer, order_id)
    oic.wait_status(w, buyer, order_id, oic.PAID)


def _row(report: dict, c: Ctx) -> dict:
    return roe.row(report, c.ids["placement"], c.ids["model"])


# ── Scenario: A purchase after a recommended click is attributed ─────────
@when("a logged-in buyer clicks a recommended listing and then pays an order for that listing")
def rah_click_then_pay(rah):
    _click_and_pay(rah)


@then("the report row for that placement and model counts that purchase")
def rah_row_counts_purchase(rah):
    def ok(report: dict) -> bool:
        return roe.num(_row(report, rah), "purchases") >= 1

    report = roe.poll_report(rah.admin, ok, timeout_s=POLL_S)
    assert ok(report), report


# ── Scenario: A purchase beacon without an order is not counted ──────────
# ── Scenario: A click on a listing the impression did not show ───────────
# ── Scenario: A reused impression id keeps its placements and models apart
# ── Scenario: A conversion on a still-open attribution window ────────────
