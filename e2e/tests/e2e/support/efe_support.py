"""Helpers for engagement-fact-events (area efe-e2e).

Black box: engagement RPCs go through the gateway (Connect JSON, via the oic helpers); facts are
observed on `engagement.events` (binary EventEnvelope, decoded without stubs) and in the
analytics warehouse (`tii_support.warehouse_rows`). The Kafka-down scenario stops and starts
redpanda through the compose wrapper named by DC_WRAPPER.
"""

from __future__ import annotations

import os
import subprocess
import time

from tests.e2e.support import plp_stack as stack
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
TYPE_PREFIX = "platform.engagement.v1."
DEFAULT_WRAPPER = os.path.expanduser("~/Library/Caches/ai-first-runs/agora-stack/dc-agora-ov.sh")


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


def favorite(w: OicWorld, buyer: Actor, listing: str) -> None:
    ok(post(w, buyer, ENGAGEMENT, "AddFavorite", {"listingId": listing_id(w, listing)}))


def unfavorite(w: OicWorld, buyer: Actor, listing: str) -> None:
    ok(post(w, buyer, ENGAGEMENT, "RemoveFavorite", {"listingId": listing_id(w, listing)}))


def follow(w: OicWorld, buyer: Actor, seller: Actor) -> None:
    ok(post(w, buyer, ENGAGEMENT, "FollowSeller", {"sellerId": seller.user_id}))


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


# ── redpanda lifecycle (destructive lane) ────────────────────────────────
def wrapper() -> str:
    return os.getenv("DC_WRAPPER", DEFAULT_WRAPPER)


def _dc(*args: str) -> None:
    res = subprocess.run([wrapper(), *args], capture_output=True, text=True, timeout=180)
    assert res.returncode == 0, f"{wrapper()} {' '.join(args)} failed: {res.stderr.strip()[:300]}"


def start_redpanda_and_settle() -> None:
    _dc("start", "redpanda")
    # wait_settled reads PLP_<SVC>_CONTAINER; point it at the real redpanda container.
    os.environ.setdefault("PLP_REDPANDA_CONTAINER", stack.redpanda_container())
    deadline = time.monotonic() + 120
    while time.monotonic() < deadline:
        if stack.rpk("cluster", "info", check=False, timeout=15).returncode == 0:
            break
        time.sleep(2)
    stack.wait_settled("redpanda")
