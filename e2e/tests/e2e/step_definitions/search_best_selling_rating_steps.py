"""Rated listings for frontend/search_rating_removed.feature (change search-bestseller-rating).

The ratings are reviews of completed orders, and the projection is observed through SearchListings at
the gateway.
"""

from __future__ import annotations

from typing import Any

from pytest_bdd import given

from tests.e2e.flows import oic_inv_flow as oi
from tests.e2e.support import review_order_support as ros
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

STARS = {"A": (5, 4), "B": (4, 3), "C": (2,)}


def num(hit: dict[str, Any] | None, key: str) -> float:
    return float((hit or {}).get(key, 0))


def hit_for(world: World, label: str, query: str | None = None, token: str | None = None):
    c = s.ctx(world)
    return s.hit_of(s.search(query or c.keyword, token=token), s.listing(world, label).id)


def wait_hit(world: World, label: str, **expected: float) -> None:
    def ok() -> bool:
        hit = hit_for(world, label)
        return hit is not None and all(abs(num(hit, k) - v) < 1e-9 for k, v in expected.items())

    s.eventually(ok, f"the hit of {label} to carry {expected}", s.VISIBLE_S)


@given(
    'published listings "A", "B", "C" and "D" matching one keyword with rating_avg 4.5, 3.5, 2 '
    "and no review"
)
def rated_abcd(world: World) -> None:
    for label in ("A", "B", "C", "D"):
        s.create_listing(world, label, stock=5)
    for label in ("A", "B", "C", "D"):
        s.wait_indexed(world, label)
    for label, ratings in STARS.items():
        for stars in ratings:
            buyer = oi.register(world, "buyer")
            lid = s.listing(world, label).id
            ros.seed_verified_review(world, buyer, s.seller_of(world), lid, stars, f"{stars} sao")
    for label, ratings in STARS.items():
        avg = sum(ratings) / len(ratings)
        wait_hit(world, label, ratingAvg=avg, reviewCount=len(ratings))
