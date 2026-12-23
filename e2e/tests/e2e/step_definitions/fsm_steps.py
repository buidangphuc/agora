"""Steps for featurestore-materialization (area fsm-e2e).

Black box: tracking beacons through the gateway edge (`POST /api/track`), favourites through the
gateway RPCs, the job as the real image on the stack network (fsm_job_flow). The analytics export
is observed on the analytics volume, the online features in the stack Redis (DB 2), the offline
output in a per-scenario temp dir. No scenario touches a container of the stack.

One batch of tracked activity is shared by the whole module (see `_shared`): the first scenario
that runs creates it and waits for the export cycle (PARQUET_EXPORT_INTERVAL_SECONDS, 300 s locally);
later scenarios find the export already holding it. Override the wait with FSM_EXPORT_WAIT_S.

Feature names inside the stored values are the ones the registry is expected to declare; they are
centralised in the constants below because the spec names the quantities, not the keys.
"""

from __future__ import annotations

import json
import os
import time
import uuid
from dataclasses import dataclass, field
from datetime import datetime, timezone

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.flows import feature_views as fv
from tests.e2e.flows import fsm_job_flow as job
from tests.e2e.support import efe_support as e
from tests.e2e.support import tii_support as tii
from tests.e2e.support.oic_order_support import Actor, OicWorld, register

EXPORT_WAIT_S = float(os.getenv("FSM_EXPORT_WAIT_S", "390"))
POLL_S = 10.0

# Feature names in the stored JSON (spec: quantities only; keys follow the registry naming).
USER_VIEWS = "views_7d"
USER_FAVOURITES = "favorites_current"
ITEM_VIEWS = "views_7d"
ITEM_FAVOURITES = "favorites_current"


def _iso(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _parse(ts: str) -> datetime:
    dt = datetime.fromisoformat(ts.replace("Z", "+00:00"))
    return dt if dt.tzinfo else dt.replace(tzinfo=timezone.utc)


@dataclass
class Shared:
    world: OicWorld
    buyer: Actor
    listing_id: str
    visitor_listing: str
    first_event_at: datetime
    exported: bool = False


_SHARED: Shared | None = None


def _post_view(listing: str, token: str | None = None, **extra) -> None:
    resp = tii.post_track(
        [tii.view(f"e2e-fsm-{tii.run_id()}", listingId=listing, **extra)], token, personalised=True
    )
    assert resp.status_code == 202 and resp.json().get("accepted") == 1, (
        resp.status_code,
        resp.text[:300],
    )


def _shared() -> Shared:
    """Create the shared activity once: a visitor view, and a new buyer's 3 views + 1 favourite."""
    global _SHARED
    if _SHARED is None:
        w = OicWorld()
        e.seller_with_listings(w, 1)
        buyer = register(w, "b1", "buyer")
        lid = e.listing_id(w, "L1")
        visitor_listing = f"e2e-fsm-{uuid.uuid4().hex[:10]}"
        _post_view(visitor_listing, anonymousId=f"e2e-anon-{uuid.uuid4()}")
        first = datetime.now(timezone.utc)
        for _ in range(3):
            _post_view(lid, token=buyer.token)
        e.favorite(w, buyer, "L1")
        _SHARED = Shared(w, buyer, lid, visitor_listing, first)
    return _SHARED


def _wait_export(s: Shared) -> dict:
    """Poll the analytics volume until the export holds the shared activity."""
    if s.exported:
        return job.inspect("probe", **_plan(s))
    deadline = time.monotonic() + EXPORT_WAIT_S
    last: dict = {}
    while time.monotonic() < deadline:
        last = job.inspect("probe", **_plan(s))
        resolved_ok = any(k for k in last["resolved"].get(s.visitor_listing, {}))
        buyer_ok = last["users"].get(s.buyer.user_id, 0) >= 3
        fact_ok = last["facts"].get(f"{s.buyer.user_id}|{s.listing_id}", 0) >= 1
        if resolved_ok and buyer_ok and fact_ok:
            s.exported = True
            return last
        time.sleep(POLL_S)
    raise AssertionError(
        f"the analytics export did not hold the activity in {EXPORT_WAIT_S}s: {last}"
    )


def _plan(s: Shared) -> dict:
    return {
        "listings": [s.visitor_listing, s.listing_id],
        "users": [s.buyer.user_id],
        "facts": [[s.buyer.user_id, s.listing_id]],
    }


@dataclass
class Ctx:
    offline: object = None
    results: list = field(default_factory=list)
    as_ofs: list = field(default_factory=list)
    data: dict = field(default_factory=dict)


@pytest.fixture
def fsm():
    c = Ctx(offline=job.new_offline_dir())
    yield c
    job.drop_offline_dir(c.offline)


def _materialize(c: Ctx, as_of: str = "") -> job.JobResult:
    r = job.run_job("materialize", c.offline, as_of=as_of)
    c.results.append(r)
    c.as_ofs.append(as_of)
    assert r.exit_code == 0, f"materialize exited {r.exit_code}:\n{r.output[-3000:]}"
    return r


def _online(key: str) -> str | None:
    cli = job.Online()
    try:
        return cli.get(key)
    finally:
        cli.close()


def _features(raw: str | None, key: str) -> dict:
    assert raw is not None, f"{key} is not in Redis DB {job.redis_db()}"
    doc = json.loads(raw)
    return doc.get("features", doc) if isinstance(doc, dict) else doc


# ── scenario 1 ───────────────────────────────────────────────────────────
@when("a visitor posts a view of a unique listing and the next export cycle completes")
def visitor_view_exported(fsm):
    s = _shared()
    fsm.data["probe"] = _wait_export(s)
    fsm.data["shared"] = s


@then(
    "tracking_events_resolved.parquet on the analytics volume contains that listing with a user_key"
)
def resolved_has_listing(fsm):
    s = fsm.data["shared"]
    keys = fsm.data["probe"]["resolved"].get(s.visitor_listing, {})
    assert keys and all(k for k in keys), f"no resolved row with a user_key: {fsm.data['probe']}"


# ── Given ────────────────────────────────────────────────────────────────
@given(parsers.parse('a seller with a published listing "{name}"'))
def seller_listing(fsm, name):
    _shared()


# ── scenario 2 ───────────────────────────────────────────────────────────
@when(
    parsers.parse(
        'a new buyer "{name}" views "{listing}" three times and favourites it, the export cycle '
        "completes, and the materialisation job runs"
    )
)
def buyer_activity_job(fsm, name, listing):
    s = _shared()
    _wait_export(s)
    fsm.data["shared"] = s
    _materialize(fsm)


@then(
    parsers.parse(
        'the online features of "{name}" under '
        + fv.label("user_activity")
        + " have 3 views in the last 7 days "
        "and 1 current favourite"
    )
)
def user_features(fsm, name):
    uid = fsm.data["shared"].buyer.user_id
    key = fv.online_key("user_activity", uid)
    f = _features(_online(key), key)
    assert f[USER_VIEWS] == 3, f
    assert f[USER_FAVOURITES] == 1, f


@then(
    parsers.parse(
        "the "
        + fv.label("item_popularity")
        + ' features of "{listing}" have at least 3 views and at least 1 '
        "current favourite"
    )
)
def item_features(fsm, listing):
    key = fv.online_key("item_popularity", fsm.data["shared"].listing_id)
    f = _features(_online(key), key)
    assert f[ITEM_VIEWS] >= 3, f
    assert f[ITEM_FAVOURITES] >= 1, f


# ── scenario 3 ───────────────────────────────────────────────────────────


# ── scenario 4 ───────────────────────────────────────────────────────────
# ── scenario 5 ───────────────────────────────────────────────────────────
# ── scenario 6 ───────────────────────────────────────────────────────────
