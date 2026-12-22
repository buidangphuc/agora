"""Steps for search/search_best_selling_rating.feature (change search-bestseller-rating).

Black box: ListingSalesChanged and ListingRatingChanged are produced to order.events and
engagement.events, the projection is observed through SearchListings at the gateway and, for
parked events, on the `search-indexer.<topic>.dlq` topics. Waiting for the indexer uses the committed offset of its
consumer group on the topic of the event, never a sleep.
"""

from __future__ import annotations

import struct
import time
import uuid
from dataclasses import dataclass
from typing import Any

from pytest_bdd import given, parsers, then, when

from tests.e2e.flows import srm_events_flow as ev
from tests.e2e.flows.oic_inv_flow import register
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

ORDER_TOPIC = "order.events"
ENGAGEMENT_TOPIC = "engagement.events"
SALES_TYPE = "platform.order.v1.ListingSalesChanged"
RATING_TYPE = "platform.engagement.v1.ListingRatingChanged"
CONSUME_S = 45.0
DLQ_S = 60.0
BEST_SELLING = "SORT_BY_BEST_SELLING"
SEMANTIC = "SEARCH_MODE_SEMANTIC"
HYBRID = "SEARCH_MODE_HYBRID"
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


def committed_offset(topic: str, partition: int) -> int:
    from confluent_kafka import Consumer, TopicPartition

    consumer = Consumer(
        {
            "bootstrap.servers": ev.brokers(),
            "group.id": ev.indexer_group(),
            "enable.auto.commit": False,
        }
    )
    try:
        return consumer.committed([TopicPartition(topic, partition)], timeout=10)[0].offset
    finally:
        consumer.close()


def wait_consumed(fact: Fact, timeout_s: float = CONSUME_S) -> None:
    deadline = time.monotonic() + timeout_s
    last = -1
    while time.monotonic() < deadline:
        last = committed_offset(fact.topic, fact.partition)
        if last > fact.offset:
            return
        time.sleep(0.5)
    raise AssertionError(
        f"the {ev.indexer_group()} group did not consume {fact.topic}[{fact.partition}]"
        f"@{fact.offset} within {timeout_s:.0f}s (committed offset {last})"
    )


def wait_all_consumed(world: World) -> None:
    for fact in _facts(world):
        wait_consumed(fact)


def buyer_token(world: World) -> str:
    c = s.ctx(world)
    if "buyer_token" not in c.extra:
        c.extra["buyer_token"] = register(world, "buyer").token
    return c.extra["buyer_token"]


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


def ids_of(world: World, labels: str) -> list[str]:
    return [s.listing(world, x.strip()).id for x in labels.split(",")]


def create_indexed(world: World, label: str, **kw: Any) -> s.Listed:
    listed = s.create_listing(world, label, stock=5, **kw)
    s.wait_indexed(world, label)
    return listed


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


def search_all(world: World, **kw: Any) -> list:
    token = buyer_token(world)
    return [s.search(s.ctx(world).keyword, token=token, **kw)]


@given(parsers.parse('a published listing "{label}" that is indexed'))
def published_indexed(world: World, label: str) -> None:
    create_indexed(world, label)
    hit = hit_for(world, label)
    assert num(hit, "soldCount") == 0 and num(hit, "reviewCount") == 0, hit


@given('published listings "A", "B" and "C" matching one keyword with sold counts 7, 0 and 3')
def abc_sold(world: World) -> None:
    for label in ("A", "B", "C"):
        s.create_listing(world, label, stock=5)
    for label in ("A", "B", "C"):
        s.wait_indexed(world, label)
    for label, sold in (("A", 7), ("B", 0), ("C", 3)):
        send_sales(world, s.listing(world, label).id, sold, at(1))
    wait_hit(world, "A", soldCount=7)
    wait_hit(world, "C", soldCount=3)
    wait_all_consumed(world)


@given(
    'published listings "A", "B", "C" and "D" matching one keyword with rating_avg 4.5, 3.5, 2 '
    "and no review"
)
def rated_abcd(world: World) -> None:
    rated_listings(world)


@given(
    parsers.parse('a published listing "{label}" with rating_avg {avg:g} and review_count {n:d}')
)
def listing_with_rating(world: World, label: str, avg: float, n: int) -> None:
    create_indexed(world, label)
    fact = send_rating(world, s.listing(world, label).id, avg, n, at(1))
    if n:
        wait_hit(world, label, ratingAvg=avg, reviewCount=n)
    else:
        wait_consumed(fact)


@when(
    parsers.parse(
        'a ListingSalesChanged for "{label}" with sold_count {n:d} and changed_at T{k:d} is published to order.events'
    )
)
def publish_sales(world: World, label: str, n: int, k: int) -> None:
    send_sales(world, s.listing(world, label).id, n, at(k))


@when(
    parsers.parse(
        'a ListingRatingChanged for "{label}" with average_rating {avg:g}, review_count {n:d} and changed_at T{k:d} is published to engagement.events'
    )
)
def publish_rating(world: World, label: str, avg: float, n: int, k: int) -> None:
    send_rating(world, s.listing(world, label).id, avg, n, at(k))


@when('a ListingChanged UPDATED for "L" with a new title is published to listing.events')
def update_title(world: World) -> None:
    c = s.ctx(world)
    listed = s.listing(world, "L")
    c.extra["new_title"] = f"{c.keyword} renamed"
    msg = ev.listing_msg(
        listed.id,
        title=c.extra["new_title"],
        seller_id=s.subject(s.seller_of(world).token),
        stock=5,
    )
    pos = ev.publish(listed.id, ev.listing_changed(ev.UPDATED, msg, time.time_ns()))
    ev.wait_consumed(*pos, s.CONSUME_S)


@when("a buyer calls SearchListings for the keyword with SORT_BY_BEST_SELLING")
def search_best_selling(world: World) -> None:
    s.ctx(world).resps = search_all(world, sort_by=BEST_SELLING)


@when(
    parsers.parse(
        "a buyer calls SearchListings for the keyword with min_rating {a:d}, then with min_rating {b:d}"
    )
)
def search_two_ratings(world: World, a: int, b: int) -> None:
    s.ctx(world).resps = search_all(world, min_rating=a) + search_all(world, min_rating=b)


@then(parsers.parse('within 30 seconds the hit of "{label}" carries sold_count {n:d}'))
def hit_sold(world: World, label: str, n: int) -> None:
    wait_hit(world, label, soldCount=n)


@then(
    parsers.parse(
        'within 30 seconds the hit of "{label}" carries rating_avg {avg:g} and review_count {n:d}'
    )
)
def hit_rating(world: World, label: str, avg: float, n: int) -> None:
    wait_hit(world, label, ratingAvg=avg, reviewCount=n)


@then('within 30 seconds the read-model title of "L" is the new title')
def new_title(world: World) -> None:
    lid = s.listing(world, "L").id
    expected = s.ctx(world).extra["new_title"]
    s.eventually(
        lambda: (ev.os_doc(lid) or {}).get("title") == expected,
        "the read-model title of L to be the new title",
        s.VISIBLE_S,
    )


@then(parsers.parse("the hits are {labels} in that order"))
def hits_in_order(world: World, labels: str) -> None:
    expected = ids_of(world, labels)
    for resp in s.ctx(world).resps:
        assert s.hit_ids(resp) == expected, resp.text


@then(parsers.parse("the first response returns only {first} and the second returns only {second}"))
def first_and_second_only(world: World, first: str, second: str) -> None:
    resps = s.ctx(world).resps
    assert set(s.hit_ids(resps[0])) == set(ids_of(world, first)), resps[0].text
    assert set(s.hit_ids(resps[1])) == set(ids_of(world, second)), resps[1].text
