"""Steps for analytics/user_erasure.feature and analytics/user_erasure_stores.feature
(change analytics-user-erasure).

Real users are registered through the gateway and seeded through public RPCs and the tracking beacon;
`UserErased` is produced to the real `identity.events` topic. Observations are read-only copies of the
DuckDB warehouse, the Parquet exports (job image), the broker, Redis and Qdrant, and the gateway's
analytics RPCs. Nothing is mocked. Redis/Qdrant/ai users are synthetic ids (no RPC creates those
keys); every key and collection a scenario creates is removed at teardown.
"""

from __future__ import annotations

import time
import uuid
from urllib.parse import quote

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.flows import feature_views as fv
from tests.e2e.flows import fsm_job_flow as fsm
from tests.e2e.support import analytics_erasure_support as aue
from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import tii_support as tii

ANALYTICS_SVC = "/platform.analytics.v1.AnalyticsQueryService"
ENG = "/platform.engagement.v1.EngagementService"
TRACK_BATCH = 25


@pytest.fixture
def aue_world(oic):
    oic.data["aue"] = {"run": uuid.uuid4().hex[:8], "ids": {}, "cleanups": []}
    yield oic
    for fn in reversed(oic.data["aue"]["cleanups"]):
        try:
            fn()
        except Exception:  # noqa: BLE001 - teardown must not mask the scenario result
            pass


def _d(w) -> dict:
    return w.data["aue"]


def _cleanup(w, fn) -> None:
    _d(w)["cleanups"].append(fn)


def _uid(w, name: str) -> str:
    if name in w.actors:
        return w.actors[name].user_id
    ids = _d(w)["ids"]
    if name not in ids:
        ids[name] = f"aue{_d(w)['run']}{name}"
    return ids[name]


def _beacon(listing_id: str, marker: str, anon: str = "") -> dict:
    body = {
        "type": "view",
        "listingId": listing_id,
        "sessionId": f"e2e-aue-sess-{marker}",
        "path": f"/e2e/aue/{marker}",
    }
    if anon:
        body["anonymousId"] = anon
    return body


def _post_views(beacons: list[dict], token: str | None) -> None:
    for i in range(0, len(beacons), TRACK_BATCH):
        chunk = beacons[i : i + TRACK_BATCH]
        resp = tii.post_track(chunk, token=token, personalised=True)
        assert resp.status_code == 202, (resp.status_code, resp.text[:300])
        assert resp.json().get("accepted") == len(chunk), resp.text[:300]


def _listing(w, name: str) -> str:
    return w.listings[name]["id"]


def _admin(w) -> s.Actor:
    return w.actors.get("admin") or s.login_admin(w)


def _funnel(w, seller_id: str) -> dict:
    body = s.ok(s.post(w, _admin(w), ANALYTICS_SVC, "GetSellerFunnel", {"sellerId": seller_id}))
    return {
        k: int(body.get(k, 0)) for k in ("impressions", "views", "adds", "orders", "purchases")
    } | {"beginCheckouts": int(body.get("beginCheckouts", 0))}


def _poll(fn, ok, what: str, timeout: float = aue.WITHIN_S):
    return aue.wait_for(fn, ok, what, timeout)


# ── seeding ──────────────────────────────────────────────────────────────
@given(parsers.parse('a seller "{name}" with listings "L1", "L2" and "L3"'))
@given(parsers.parse('a seller "{name}" with a listing "L1"'))
def seller_three(aue_world, name):
    seller = s.register(aue_world, name, "seller")
    for ln in ("L1", "L2", "L3"):
        s.create_listing(aue_world, ln, seller, 200)


@given(parsers.parse('a buyer "{name}"'))
def a_buyer(aue_world, name):
    s.register(aue_world, name, "buyer")


@given(parsers.parse('"{name}" has {k:d} tracking views of "L1" in the warehouse'))
def tracking_views(aue_world, name, k):
    actor, marker = aue_world.actors[name], uuid.uuid4().hex[:10]
    _post_views(
        [_beacon(_listing(aue_world, "L1"), f"{marker}-{i}") for i in range(k)], actor.token
    )
    aue.wait_rows(
        "SELECT event_id FROM tracking_events WHERE principal_id = ?",
        [actor.user_id],
        k,
        f"tracking rows of {name}",
    )


@given(
    parsers.parse(
        '"{name}" has {k:d} tracking views of "L1" under anonymous ids "A1" and "A2", '
        "each also used by {m:d} anonymous views before login"
    )
)
def tracking_views_stitched(aue_world, name, k, m):
    actor = aue_world.actors[name]
    a1, a2 = (f"e2e-aue-anon-{uuid.uuid4().hex[:10]}-{n}" for n in (1, 2))
    _d(aue_world)["anon"] = {"A1": a1, "A2": a2}
    lid = _listing(aue_world, "L1")
    pre = [_beacon(lid, uuid.uuid4().hex[:10], anon) for anon in (a1, a2) for _ in range(m)]
    if pre:
        _post_views(pre, None)
    own = [_beacon(lid, uuid.uuid4().hex[:10], (a1, a2)[i % 2]) for i in range(k)]
    _post_views(own, actor.token)
    expected = k + len(pre)
    sql = "SELECT event_id FROM tracking_events WHERE principal_id = ? OR anonymous_id IN (?, ?)"
    rows = aue.wait_rows(sql, [actor.user_id, a1, a2], expected, "stitched tracking rows")
    assert len(rows) == expected, f"expected {expected} rows, found {len(rows)}"
    _d(aue_world)["tracking_event_ids"] = sorted(r[0] for r in rows)


@given(parsers.parse('"{name}" has a paid order of "L1", "L2" and "L3" in the warehouse'))
def paid_order(aue_world, name):
    buyer = aue_world.actors[name]
    s.post(aue_world, buyer, s.CART, "ClearCart", {})
    s.ensure_address(aue_world, buyer)
    for ln in ("L1", "L2", "L3"):
        s.add_to_cart(aue_world, buyer, ln, 1)
    orders = s.ok(s.checkout(aue_world, buyer)).get("orders", [])
    assert orders, "checkout created no order"
    for order in orders:
        s.pay_order(aue_world, buyer, order["id"])
        s.wait_status(aue_world, buyer, order["id"], s.PAID)
    _d(aue_world).setdefault("orders", {})[name] = [o["id"] for o in orders]
    aue.wait_rows(
        "SELECT order_id FROM order_facts WHERE buyer_id = ?", [buyer.user_id], 3, "order_facts"
    )


@given(parsers.parse('"{name}" has a favourite of "L1" in the warehouse'))
def one_favourite(aue_world, name):
    actor = aue_world.actors[name]
    s.ok(s.post(aue_world, actor, ENG, "AddFavorite", {"listingId": _listing(aue_world, "L1")}))
    aue.wait_rows(
        "SELECT fact FROM engagement_facts WHERE user_id = ?", [actor.user_id], 1, "favourite fact"
    )


@given(parsers.parse('"{name}" follows the seller "{seller}" in the warehouse'))
def follows(aue_world, name, seller):
    actor, sid = aue_world.actors[name], aue_world.actors[seller].user_id
    s.ok(s.post(aue_world, actor, ENG, "FollowSeller", {"sellerId": sid}))
    aue.wait_rows(
        "SELECT user_id FROM follows_current WHERE seller_id = ?", [sid], 1, "follows_current"
    )


# ── recording ────────────────────────────────────────────────────────────
@given(parsers.parse('the tracking rows of "{name}" are recorded'))
def record_rows(aue_world, name):
    _d(aue_world).setdefault("rows", {})[name] = _tracking_rows(_uid(aue_world, name))
    assert _d(aue_world)["rows"][name], f"no tracking rows recorded for {name}"


def _tracking_rows(uid: str) -> list[tuple]:
    rows = tii.warehouse_query("SELECT * FROM tracking_events WHERE principal_id = ?", [uid])
    return sorted(rows, key=repr)


# ── events ───────────────────────────────────────────────────────────────
@when(parsers.parse('a UserErased event for "{name}" is produced'))
@when(parsers.parse('a UserErased event for the synthetic user "{name}" is produced'))
@when(parsers.parse('a UserErased event for the seeded user "{name}" is produced'))
def produce_erased(aue_world, name):
    _d(aue_world).setdefault("events", {})[name] = ev.publish_user_erased(_uid(aue_world, name))


@when(
    parsers.parse(
        'a UserErased event naming the id of "{name}" without its last character is produced'
    )
)
def produce_prefix(aue_world, name):
    _d(aue_world)["events"] = {name: ev.publish_user_erased(aue_world.actors[name].user_id[:-1])}


# ── late events ──────────────────────────────────────────────────────────
@when(parsers.parse('within 60 seconds no warehouse table contains the id of "{name}"'))
def when_no_hits(aue_world, name):
    aue.wait_no_warehouse_hits([_uid(aue_world, name)])


@when(parsers.parse("the analytics erasure consumer group has no lag"))
def when_analytics_caught_up(aue_world):
    ev.wait_group_caught_up(aue.ANALYTICS_GROUP)


# ── Then: warehouse ──────────────────────────────────────────────────────
@then(parsers.parse('within 60 seconds no warehouse table contains the id of "{name}"'))
def then_no_hits(aue_world, name):
    aue.wait_no_warehouse_hits([_uid(aue_world, name)])


@then("the analytics erasure consumer group has no lag")
def then_analytics_caught_up(aue_world):
    ev.wait_group_caught_up(aue.ANALYTICS_GROUP)


@then(parsers.parse('the tracking rows of "{name}" are identical to the recorded ones'))
def rows_identical(aue_world, name):
    want = _d(aue_world)["rows"][name]
    got = _tracking_rows(_uid(aue_world, name))
    assert got == want, f"rows of {name} changed: {len(want)} before, {len(got)} after"


# ── Parquet ──────────────────────────────────────────────────────────────
@given(parsers.parse('the Parquet export files contain the id of "{name}"'))
def parquet_has(aue_world, name):
    aue.wait_parquet([_uid(aue_world, name)], present=True)


@when(parsers.parse('after one export cycle the Parquet files hold no id of "{name}"'))
def parquet_clean_when(aue_world, name):
    aue.wait_parquet([_uid(aue_world, name)], present=False)


@then(
    parsers.parse(
        'after one export cycle a scan of the Parquet files for the id of "{name}", "A1" and "A2" '
        "finds zero matches"
    )
)
def parquet_clean_anon(aue_world, name):
    anon = _d(aue_world)["anon"]
    aue.wait_parquet([_uid(aue_world, name), anon["A1"], anon["A2"]], present=False)


# ── recsys / ai / featurestore ─────────────────────────────────────
def _recsys_keys(uid: str) -> list[str]:
    return [
        f"recs:v1:gen:e2eg1:user:{uid}",
        f"recs:v1:gen:e2eg2:user:{uid}",
        f"recs:v1:user:{uid}",
        f"recs:nearline:user:{uid}:items",
        f"recs:nearline:user:{uid}:cats",
    ]


def _collection(w) -> str:
    d = _d(w)
    if "collection" not in d:
        d["collection"] = aue.new_user_collection()
        _cleanup(w, lambda: aue.drop_collection(d["collection"]))
    return d["collection"]


def _redis(w, db: int | None = None) -> aue.Redis:
    r = aue.Redis(db)
    _cleanup(w, r.close)
    return r


def _seed_recsys(w, name: str) -> None:
    uid = _uid(w, name)
    r = _redis(w)
    keys = _recsys_keys(uid)
    for key in keys:
        r.set(key)
    _cleanup(w, lambda: aue.Redis().delete(*keys))
    aue.put_user_point(_collection(w), uid)


@given(
    parsers.parse(
        'a recsys user "{name}" with recommendation keys under two generations, a legacy key, '
        "two nearline keys and a Qdrant vector"
    )
)
@given(parsers.parse('a recsys user "{name}" with the same keys'))
def recsys_user(aue_world, name):
    _seed_recsys(aue_world, name)


def _recsys_left(w, name: str) -> tuple[list[str], int]:
    uid = _uid(w, name)
    r = aue.Redis()
    try:
        return r.containing(uid), aue.user_points(_collection(w), uid)
    finally:
        r.close()


@then(
    parsers.parse(
        'within 60 seconds zero Redis keys and zero Qdrant points contain the id of "{name}"'
    )
)
def recsys_gone_within(aue_world, name):
    _poll(
        lambda: _recsys_left(aue_world, name), lambda v: not v[0] and v[1] == 0, "recsys state of U"
    )


@then(parsers.parse('the keys and the Qdrant point of "{name}" are unchanged'))
def recsys_kept(aue_world, name):
    keys, points = _recsys_left(aue_world, name)
    assert sorted(keys) == sorted(_recsys_keys(_uid(aue_world, name))), keys
    assert points == 1, points


# ── featurestore ─────────────────────────────────────────────────────────
@given(
    parsers.parse(
        'the featurestore online store holds user_activity and user_preferences keys of "{name}"'
    )
)
def fs_keys(aue_world, name):
    uid = aue_world.actors[name].user_id
    keys = [fv.online_key(name, uid) for name in ("user_activity", "user_preferences")]
    r = _redis(aue_world, fsm.redis_db())
    for key in keys:
        r.set(key)
    _cleanup(aue_world, lambda: aue.Redis(fsm.redis_db()).delete(*keys))
    _d(aue_world)["fs_keys"] = keys


@given(
    parsers.parse(
        'the seeded user "{name}" also has recommendation keys, a Qdrant vector, featurestore keys '
        "and a chat session"
    )
)
def seeded_everywhere(aue_world, name):
    """Also posts a visitor's view, so the later materialize run has a user left after the erasure."""
    uid = aue_world.actors[name].user_id
    marker = uuid.uuid4().hex[:10]
    _post_views([_beacon(_listing(aue_world, "L1"), marker, f"e2e-aue-anon-{marker}")], None)
    _seed_recsys(aue_world, name)
    fs_keys(aue_world, name)
    key = f"chat:session:{quote(uid, safe='')}:1"
    _redis(aue_world).set(key)
    _cleanup(aue_world, lambda: aue.Redis().delete(key))


@when("the materialize job runs")
def run_materialize(aue_world):
    offline = fsm.new_offline_dir()
    _cleanup(aue_world, lambda: fsm.drop_offline_dir(offline))
    _d(aue_world)["offline"] = offline
    res = fsm.run_job("materialize", offline)
    assert res.exit_code == 0, f"materialize exited {res.exit_code}:\n{res.output[-3000:]}"


@then(
    parsers.parse(
        'both featurestore keys of "{name}" are gone and no featurestore key has an erased entity'
    )
)
def fs_keys_gone(aue_world, name):
    r = aue.Redis(fsm.redis_db())
    try:
        left = [k for k in _d(aue_world)["fs_keys"] if r.exists(k)]
        erased = r.containing("erased:")
        others = [
            k
            for k in r.containing(fv.online_key("user_activity", ""))
            if aue_world.actors[name].user_id not in k
        ]
    finally:
        r.close()
    assert not left, f"stale keys survived the reconcile: {left}"
    assert not [k for k in erased if k.startswith("fs:")], erased
    assert others, "the reconcile removed every other user's keys"


@then("the parity check passes")
def parity_passes(aue_world):
    res = fsm.run_job("parity", _d(aue_world)["offline"])
    assert res.exit_code == 0, f"parity exited {res.exit_code}:\n{res.output[-2000:]}"


# ── end to end and stack wiring ──────────────────────────────────────────
@then(
    parsers.parse(
        'the warehouse, Parquet files, Redis and Qdrant contain zero occurrences of the id of "{name}"'
    )
)
def everywhere_clean(aue_world, name):
    uid = aue_world.actors[name].user_id
    aue.wait_no_warehouse_hits([uid])
    assert sum(aue.parquet_hits([uid]).values()) == 0
    for db in (None, fsm.redis_db()):
        r = aue.Redis(db)
        try:
            assert not r.containing(uid), f"Redis DB {db} still holds {r.containing(uid)}"
        finally:
            r.close()
    _poll(lambda: aue.user_points(_collection(aue_world), uid), lambda n: n == 0, "Qdrant points")


@then("the three erasure DLQ topics hold zero records for that event")
def three_dlqs_empty(aue_world):
    eid = next(iter(_d(aue_world)["events"].values()))
    for topic in aue.ALL_DLQS:
        ev.assert_dlq_empty(topic, eid.encode())


@then("the three erasure DLQ topics exist on the broker")
def dlq_topics_exist(aue_world):
    missing = [t for t in aue.ALL_DLQS if not ev.topic_exists(t)]
    assert not missing, f"DLQ topics missing on the broker: {missing}"


@then("the analytics, recsys and ai erasure consumer groups exist")
def groups_exist(aue_world):
    from tests.e2e.support import plp_stack as stack

    missing = [
        g
        for g in (aue.ANALYTICS_GROUP, aue.RECSYS_GROUP, aue.AI_GROUP)
        if not stack.group_exists(g)
    ]
    assert not missing, f"erasure consumer groups not running: {missing}"
    time.sleep(0)
