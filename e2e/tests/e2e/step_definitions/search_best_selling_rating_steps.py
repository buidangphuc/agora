"""Sales and rating events, shared by frontend/search_rating_removed.feature and the search sort steps
(change search-bestseller-rating).

ListingSalesChanged and ListingRatingChanged are produced to order.events and engagement.events, and the
projection is observed through SearchListings at the gateway.
"""

from __future__ import annotations

import struct
import time
import uuid
from dataclasses import dataclass
from typing import Any

from pytest_bdd import given

from tests.e2e.flows import srm_events_flow as ev
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

ORDER_TOPIC = "order.events"
ENGAGEMENT_TOPIC = "engagement.events"
SALES_TYPE = "platform.order.v1.ListingSalesChanged"
RATING_TYPE = "platform.engagement.v1.ListingRatingChanged"
_BASE_NS = time.time_ns() - 7_200 * 1_000_000_000


def at(k: int) -> int:
    return _BASE_NS + k * 60 * 1_000_000_000


@dataclass
class Fact:
    kind: str
    topic: str
    key: str
    raw: bytes
    event_id: str
    partition: int
    offset: int


def _envelope(type_name: str, payload: bytes, event_id: str, occurred_ns: int) -> bytes:
    return (
        ev._str(1, event_id)
        + ev._str(2, type_name)
        + ev._bytes(3, ev.timestamp(occurred_ns))
        + ev._bytes(7, payload)
    )


def _facts(world: World) -> list[Fact]:
    return s.ctx(world).extra.setdefault("facts", [])


def _record(world: World, kind: str, topic: str, key: str, raw: bytes, event_id: str) -> Fact:
    partition, offset = ev.publish(key, raw, topic=topic)
    fact = Fact(kind, topic, key, raw, event_id, partition, offset)
    _facts(world).append(fact)
    s.ctx(world).extra[f"last:{kind}"] = fact
    return fact


def send_sales(world: World, listing_id: str, sold: int, changed_ns: int | None) -> Fact:
    event_id = str(uuid.uuid4())
    payload = (ev._str(1, listing_id) if listing_id else b"") + ev._int(2, sold)
    if changed_ns is not None:
        payload += ev._bytes(3, ev.timestamp(changed_ns))
    raw = _envelope(SALES_TYPE, payload, event_id, time.time_ns())
    return _record(world, "sales", ORDER_TOPIC, listing_id, raw, event_id)


def send_rating(
    world: World, listing_id: str, avg: float, count: int, changed_ns: int | None
) -> Fact:
    event_id = str(uuid.uuid4())
    payload = (ev._str(1, listing_id) if listing_id else b"") + ev._varint((2 << 3) | 1)
    payload += struct.pack("<d", float(avg)) + ev._int(3, count)
    if changed_ns is not None:
        payload += ev._bytes(4, ev.timestamp(changed_ns))
    raw = _envelope(RATING_TYPE, payload, event_id, time.time_ns())
    return _record(world, "rating", ENGAGEMENT_TOPIC, listing_id, raw, event_id)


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


def rated_listings(world: World) -> None:
    for label in ("A", "B", "C", "D"):
        s.create_listing(world, label, stock=5)
    for label in ("A", "B", "C", "D"):
        s.wait_indexed(world, label)
    for label, avg, count in (("A", 4.5, 2), ("B", 3.5, 1), ("C", 2.0, 1)):
        send_rating(world, s.listing(world, label).id, avg, count, at(1))
    wait_hit(world, "A", ratingAvg=4.5, reviewCount=2)
    wait_hit(world, "B", ratingAvg=3.5, reviewCount=1)
    wait_hit(world, "C", ratingAvg=2.0, reviewCount=1)


@given(
    'published listings "A", "B", "C" and "D" matching one keyword with rating_avg 4.5, 3.5, 2 '
    "and no review"
)
def rated_abcd(world: World) -> None:
    rated_listings(world)
