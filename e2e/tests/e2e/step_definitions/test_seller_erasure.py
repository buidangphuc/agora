"""Binds domain/seller_erasure.feature (change domain-seller-erasure, initiative trust-legal).

A UserErased envelope is produced to the real identity.events topic; every effect is read through the
gateway, the broker (listing.events, identity.events.listing.dlq, consumer-group lag) and, where no
RPC reaches it, listing_db (counts, and seeding of states no RPC can produce).
"""

from __future__ import annotations

import time

from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support import seller_erasure_support as se
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

scenarios("domain/seller_erasure.feature")

INDEX_S = 90.0
EFFECT_S = 60.0


def _x(world: World) -> dict:
    x = world.state.extra.setdefault("sel", {})
    x.setdefault("sellers", {})
    x.setdefault("listings", {})
    x.setdefault("owned", {})
    x.setdefault("events", {})
    x.setdefault("since_ms", int(time.time() * 1000) - 5000)
    return x


def _seller(world: World, name: str) -> dict:
    return _x(world)["sellers"][name]


def _lid(world: World, name: str) -> str:
    return _x(world)["listings"][name][0]


def _new_seller(world: World, name: str) -> dict:
    x = _x(world)
    user = se.new_seller(f"sel_{name.lower()}")
    x["sellers"][name] = user
    x["owned"][name] = []
    return user


def _add(world: World, seller: str, label: str, variants: int = 0) -> str:
    x = _x(world)
    lid, title = se.create_listing(_seller(world, seller), variants=variants)
    x["listings"][label] = (lid, title)
    x["owned"][seller].append(lid)

    def cleanup() -> None:
        try:
            se.psql(f"DELETE FROM listings WHERE id::text = {se.lit(lid)}")
        except AssertionError:
            pass

    world.add_cleanup(cleanup)
    return lid


def _findable(world: World, label: str) -> None:
    lid, title = _x(world)["listings"][label]
    s.eventually(lambda: lid in se.search_hits(title), "listing in search", timeout_s=INDEX_S)


def _publish(world: World, name: str, **kw) -> str:
    eid = ev.publish_user_erased(_seller(world, name)["id"], **kw)
    _x(world)["events"].setdefault(name, []).append(eid)
    return eid


# ── Givens ───────────────────────────────────────────────────────────────
@given(
    parsers.parse(
        'an erasure seller "{name}" with listings "P1" published, "V" published with 2 variants, '
        '"R" pending_review, "D" draft, "H" held and "B" banned'
    )
)
def seller_all_statuses(world: World, name: str) -> None:
    _new_seller(world, name)
    for label in ("P1", "R", "D", "H", "B"):
        _add(world, name, label)
    _add(world, name, "V", variants=2)
    for label, status in (("R", "pending_review"), ("D", "draft"), ("H", "held"), ("B", "banned")):
        se.set_status(_lid(world, label), status)
    assert se.count_listings(_seller(world, name)["id"]) == 6, "seeded listings missing"
    assert se.count_variants(_seller(world, name)["id"]) == 2, "seeded variants missing"


@given(parsers.parse('an erasure seller "{name}" with a published listing "{label}"'))
def seller_listing(world: World, name: str, label: str) -> None:
    _new_seller(world, name)
    _add(world, name, label)
    assert se.get_listing(_lid(world, label)).status_code == 200


@given(parsers.parse('the listing "{label}" is findable in search'))
def listing_is_findable(world: World, label: str) -> None:
    _findable(world, label)


# ── Whens ────────────────────────────────────────────────────────────────
@when(parsers.parse('a UserErased event for the erasure seller "{name}" is consumed'))
def when_erased(world: World, name: str) -> None:
    _publish(world, name, roles=("seller",))


# ── Thens ────────────────────────────────────────────────────────────────
@then(parsers.parse('{n:d} listings and {m:d} variants remain for the erasure seller "{name}"'))
def then_none_remain(world: World, n: int, m: int, name: str) -> None:
    sid = _seller(world, name)["id"]
    ev.wait_for(
        lambda: (se.count_listings(sid), se.count_variants(sid)),
        lambda v: v == (n, m),
        f"listings and variants of {name} after UserErased",
        timeout=EFFECT_S,
    )


@then(parsers.parse('exactly 1 DELETED event exists for each of the {n:d} listings of "{name}"'))
def then_one_deleted_each(world: World, n: int, name: str) -> None:
    x = _x(world)
    expected = set(x["owned"][name])
    assert len(expected) == n, f"expected {n} listings, tracked {len(expected)}"
    ev.wait_group_caught_up(se.ERASURE_GROUP)
    got = se.wait_deleted(sorted(expected), x["since_ms"])
    dupes = {i: len(got[i]) for i in expected if len(got[i]) != 1}
    assert not dupes, f"listings with a DELETED event count other than 1: {dupes}"


@then(parsers.parse('within {sec:d} seconds a search for the title of "{label}" returns 0 results'))
def then_not_searchable(world: World, sec: int, label: str) -> None:
    lid, title = _x(world)["listings"][label]
    s.eventually(
        lambda: lid not in se.search_hits(title), "listing gone from search", timeout_s=float(sec)
    )
    assert se.search_hits(title) == [], "search still returns results for the erased title"


@then(parsers.parse('GetListing for "{label}" returns not_found'))
def then_get_not_found(world: World, label: str) -> None:
    lid = _lid(world, label)
    ev.wait_for(
        lambda: se.get_listing(lid).status_code,
        lambda c: c == 404,
        f"GetListing {lid} should be not_found",
        timeout=EFFECT_S,
    )
    assert se.get_listing(lid).json().get("code") == "not_found"


@then(
    parsers.parse(
        'the erasure seller "{name}" cannot create a listing with a token that is still valid'
    )
)
def then_cannot_create(world: World, name: str) -> None:
    seller = _seller(world, name)
    resp = se.post_listing(
        seller,
        {
            "title": "Created after the erasure",
            "categoryId": "cat-laptop",
            "price": 100000,
            "stock": 1,
            "currency": "VND",
        },
    )
    assert resp.status_code == 403, f"CreateListing {resp.status_code}: {resp.text}"
    assert resp.json().get("code") == "permission_denied"
    assert se.count_listings(seller["id"]) == 0
