"""Steps for engagement-fact-events (area efe-e2e) on the warehouse.

Real, distinct users per scenario (one seller, its buyers); every RPC goes through the gateway.
Facts are asserted in the DuckDB warehouse, never through mocks.
"""

from __future__ import annotations

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import efe_support as e
from tests.e2e.support import tii_support as tii
from tests.e2e.support.oic_order_support import Actor, OicWorld, register


@pytest.fixture
def efe():
    w = OicWorld()
    w.data["rp_stopped"] = False
    yield w
    if w.data["rp_stopped"]:  # never leave redpanda stopped for the next scenario
        e.start_redpanda_and_settle()


def _buyer(w: OicWorld, name: str) -> Actor:
    return w.actors[name]


def _seller(w: OicWorld) -> Actor:
    return w.actors["seller"]


# ── Given ────────────────────────────────────────────────────────────────
@given(parsers.parse('a seller with {n:d} published listing "{name}"'))
def seller_one(efe, n, name):
    e.seller_with_listings(efe, n)
    efe.listings[name] = efe.listings.pop("L1")


@given(parsers.re(r"a seller with (?P<n>\d+) published listings"))
def seller_many(efe, n):
    e.seller_with_listings(efe, int(n))


@given(parsers.parse('a buyer "{name}"'))
def a_buyer(efe, name):
    register(efe, name, "buyer")


@when(parsers.parse('"{name}" adds "L1" and "L2" to their favourites and then removes "L1"'))
def add_two_remove_first(efe, name):
    b = _buyer(efe, name)
    e.favorite(efe, b, "L1")
    e.favorite(efe, b, "L2")
    e.unfavorite(efe, b, "L1")


@when(parsers.parse('"{name}" follows the seller'))
def follow_seller(efe, name):
    e.follow(efe, _buyer(efe, name), _seller(efe))


# ── Then: warehouse ──────────────────────────────────────────────────────
@then(
    parsers.parse(
        'engagement_facts holds three rows for "{name}" and favorites_current lists only "L2" for "{name2}"'
    )
)
def warehouse_favorites(efe, name, name2):
    uid = _buyer(efe, name).user_id
    rows = tii.warehouse_rows(
        "SELECT fact, listing_id FROM engagement_facts WHERE user_id = ?",
        [uid],
        until=lambda r: len(r) >= 3,
        settle_s=4.0,
    )
    l1, l2 = e.listing_id(efe, "L1"), e.listing_id(efe, "L2")
    assert sorted(rows) == sorted(
        [("favorite_added", l1), ("favorite_added", l2), ("favorite_removed", l1)]
    ), rows
    current = tii.warehouse_rows(
        "SELECT listing_id FROM favorites_current WHERE user_id = ?",
        [uid],
        until=lambda r: r == [(l2,)],
    )
    assert current == [(l2,)], current


@then(parsers.parse('follows_current lists "{name}" and the seller'))
def warehouse_follow(efe, name):
    uid, sid = _buyer(efe, name).user_id, _seller(efe).user_id
    rows = tii.warehouse_rows(
        "SELECT user_id, seller_id FROM follows_current WHERE user_id = ?",
        [uid],
        until=lambda r: (uid, sid) in r,
    )
    assert rows == [(uid, sid)], rows
