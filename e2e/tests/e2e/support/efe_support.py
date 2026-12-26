"""Helpers for engagement-fact-events (area efe-e2e).

Black box: engagement RPCs go through the gateway (Connect JSON, via the oic helpers).
"""

from __future__ import annotations

from tests.e2e.support.oic_order_support import (
    Actor,
    OicWorld,
    create_listing,
    ok,
    post,
    register,
)

ENGAGEMENT = "/platform.engagement.v1.EngagementService"
TOPIC = "engagement.events"
DLQ_TOPIC = "engagement.events.analytics.dlq"


# ── actors ───────────────────────────────────────────────────────────────
def new_world() -> OicWorld:
    return OicWorld()


def seller_with_listings(w: OicWorld, n: int = 1) -> Actor:
    seller = register(w, "seller", "seller")
    for i in range(n):
        create_listing(w, f"L{i + 1}", seller, 50)
    return seller


def listing_id(w: OicWorld, name: str) -> str:
    return w.listings[name]["id"]


def review(w: OicWorld, buyer: Actor, listing: str, rating: int, comment: str, order: str) -> None:
    ok(
        post(
            w,
            buyer,
            ENGAGEMENT,
            "CreateReview",
            {
                "listingId": listing_id(w, listing),
                "rating": rating,
                "comment": comment,
                "orderId": order,
            },
        )
    )
