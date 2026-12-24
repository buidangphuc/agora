"""Steps for order-facts-buyer (area ofb).

Real stack: a buyer pays a two-line order through the gateway; the order reaches `order_facts` via
Kafka and is exported to `order_facts.parquet` on the analytics volume (read through the job image).
The job runs as the real image on the stack network and writes Redis DB 3. The window, count and
missing-buyer scenarios feed that same image synthetic order lines (ofb_flow.make_inputs).

One batch is shared by the real-stack scenarios (see `_shared`): a buyer who agreed to personalisation
and one who refused it, each with views and a paid order. The first scenario that needs it creates it and waits for the export (PARQUET_EXPORT_INTERVAL_SECONDS, 300 s locally).
Override the wait with OFB_EXPORT_WAIT_S.
"""

from __future__ import annotations

import json
import os
import time
import uuid
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path

import pytest
from pytest_bdd import then, when

from tests.e2e.flows import feature_views as fv
from tests.e2e.flows import fsd_job_flow as fsd
from tests.e2e.flows import fsm_job_flow as fsm
from tests.e2e.flows import ofb_flow as ofb
from tests.e2e.support import efe_support as e
from tests.e2e.support import oic_order_support as oic
from tests.e2e.support import tii_support as tii
from tests.e2e.support.oic_order_support import Actor, OicWorld, register

EXPORT_WAIT_S = float(os.getenv("OFB_EXPORT_WAIT_S", "390"))
POLL_S = 10.0
FEATURE = "paid_orders_30d"


def _iso(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _naive(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S")


@dataclass
class Shared:
    buyer: Actor
    order_id: str
    listings: list[str]
    refused: Actor
    refused_order_id: str
    rows: list[dict] = field(default_factory=list)
    exported: bool = False


_SHARED: Shared | None = None


def _view(w: OicWorld, buyer: Actor, *, personalised: bool) -> None:
    body = tii.view(f"e2e-ofb-{uuid.uuid4().hex[:10]}", listingId=e.listing_id(w, "L1"))
    resp = tii.post_track([body], buyer.token, personalised=personalised)
    assert resp.status_code == 202, (resp.status_code, resp.text[:300])


def _pay(w: OicWorld, buyer: Actor, *listings: str) -> str:
    oic.post(w, buyer, oic.CART, "ClearCart", {})
    oic.ensure_address(w, buyer)
    for name in listings:
        oic.add_to_cart(w, buyer, name, 1)
    orders = oic.ok(oic.checkout(w, buyer)).get("orders", [])
    assert len(orders) == 1, f"one seller, one checkout -> one order, got {orders}"
    order_id = orders[0]["id"]
    oic.pay_order(w, buyer, order_id)
    oic.wait_status(w, buyer, order_id, oic.PAID)
    return order_id


def _shared() -> Shared:
    """Two new buyers view a listing and pay one order each, once per module.

    The first agreed to personalisation and orders two listings of one seller. The second refused it,
    then favourites the listing and orders it.
    """
    global _SHARED
    if _SHARED is None:
        w = OicWorld()
        e.seller_with_listings(w, 2)
        buyer = register(w, "b1", "buyer")
        _view(w, buyer, personalised=True)
        order_id = _pay(w, buyer, "L1", "L2")
        refused = register(w, "b2", "buyer")
        _view(w, refused, personalised=False)
        e.favorite(w, refused, "L1")
        refused_order_id = _pay(w, refused, "L1")
        listings = [e.listing_id(w, "L1"), e.listing_id(w, "L2")]
        _SHARED = Shared(buyer, order_id, listings, refused, refused_order_id)
    return _SHARED


def _wait_export(s: Shared) -> Shared:
    """Poll the analytics volume until the exports hold the orders, the views and the favourite."""
    if s.exported:
        return s
    favourite = [s.refused.user_id, s.listings[0]]
    deadline = time.monotonic() + EXPORT_WAIT_S
    orders: list[dict] = []
    probe: dict = {}
    while time.monotonic() < deadline:
        orders = ofb.inspect_orders([s.order_id, s.refused_order_id])["rows"]
        probe = fsm.inspect(
            "probe", users=[s.buyer.user_id, s.refused.user_id], facts=[favourite], listings=[]
        )
        views = all(probe["users"].get(b.user_id) for b in (s.buyer, s.refused))
        if len(orders) >= 3 and views and probe["facts"].get("|".join(favourite)):
            s.rows = [r for r in orders if r["order_id"] == s.order_id]
            s.exported = True
            return s
        time.sleep(POLL_S)
    raise AssertionError(f"the export did not hold the batch in {EXPORT_WAIT_S}s: {orders} {probe}")


@dataclass
class Ctx:
    offline: Path
    inputs: Path | None = None
    as_of: str = ""
    user: str = ""
    result: fsm.JobResult | None = None
    data: dict = field(default_factory=dict)


@pytest.fixture
def ofbx():
    c = Ctx(offline=fsm.new_offline_dir())
    yield c
    fsm.drop_offline_dir(c.offline)
    if c.inputs is not None:
        ofb.drop(c.inputs)


def _online_row(view: str, user: str) -> dict | None:
    key = fv.online_key(view, user)
    cli = ofb.online()
    try:
        raw = cli.get(key)
    finally:
        cli.close()
    if raw is None:
        return None
    doc = json.loads(raw)
    return doc.get("features", doc)


def _materialize(c: Ctx, *, synthetic: bool) -> None:
    r = ofb.run_job("materialize", c.offline, as_of=c.as_of, inputs=c.inputs if synthetic else None)
    c.result = r
    assert r.exit_code == 0, f"materialize exited {r.exit_code}:\n{r.output[-3000:]}"


def _synthetic(c: Ctx, lines_for_user) -> None:
    """Run the job over synthetic order lines; lines_for_user(user, as_of) builds them."""
    now = datetime.now(timezone.utc).replace(microsecond=0)
    c.as_of = _iso(now)
    c.user = f"ofb-{uuid.uuid4().hex[:12]}"
    c.inputs = ofb.make_inputs(lines_for_user(c.user, now))
    _materialize(c, synthetic=True)


# ── order-facts: A paid order's lines carry the buyer ────────────────────
@when(
    "a buyer pays an order with two lines of different listings and the next export cycle completes"
)
def ofb_buyer_pays_two_lines(ofbx):
    ofbx.data["shared"] = _wait_export(_shared())


@then(
    "order_facts.parquet on the analytics volume has two rows for that order, each with buyer_id "
    "equal to that buyer's user id"
)
def ofb_rows_carry_buyer(ofbx):
    s: Shared = ofbx.data["shared"]
    assert s.buyer.user_id, "the registered buyer has no user id"
    assert len(s.rows) == 2, s.rows
    assert {r["listing_id"] for r in s.rows} == set(s.listings), s.rows
    assert [r["buyer_id"] for r in s.rows] == [s.buyer.user_id] * 2, s.rows


# ── feature-materialization: A paid order becomes a user feature ─────────
@when(
    "a new buyer who agreed to personalisation views a listing and pays one order, the export cycle "
    "completes, and the materialisation job runs"
)
def ofb_paid_order_job(ofbx):
    ofbx.data["shared"] = _wait_export(_shared())
    ofbx.as_of = ""
    _materialize(ofbx, synthetic=False)


@then(f"the online paid_orders_30d of that buyer under {fv.label('user_activity')} is 1")
def ofb_online_paid_orders(ofbx):
    uid = ofbx.data["shared"].buyer.user_id
    f = _online_row("user_activity", uid)
    assert f is not None, f"no user_activity row of the buyer in Redis DB {ofb.REDIS_DB}"
    assert f[FEATURE] == 1, f
    assert f["views_7d"] == 1, f


# ── feature-materialization: A buyer who refused personalisation has no user features ──
@when(
    "a buyer who refused personalisation views and favourites a listing and pays one order, the export "
    "cycle completes, and the materialisation and dataset jobs run"
)
def ofb_refused_buyer_jobs(ofbx):
    ofbx.data["shared"] = _wait_export(_shared())
    ofbx.as_of = ""
    _materialize(ofbx, synthetic=False)
    r = ofb.run_job("dataset", ofbx.offline)
    assert r.exit_code == 0, f"dataset exited {r.exit_code}:\n{r.output[-3000:]}"


@then(
    f"that buyer has no online {fv.label('user_activity')} or {fv.label('user_preferences')} row "
    f"and no {fv.label('als_interactions')} row"
)
def ofb_refused_buyer_is_absent(ofbx):
    s: Shared = ofbx.data["shared"]
    refused, agreed = s.refused.user_id, s.buyer.user_id
    for view in ("user_activity", "user_preferences"):
        assert _online_row(view, agreed) is not None, f"no {view} row of the buyer who agreed"
        assert _online_row(view, refused) is None, f"{view} has a row of the buyer who refused"
    (built,) = fsd.inspect("datasets", ofbx.offline, users=[refused, agreed])["files"]
    assert built["users"][agreed], "als_interactions has no row of the buyer who agreed"
    assert built["users"][refused] == [], built["users"][refused]


# ── Only orders in the 30 days before AS_OF count ────────────────────────
# ── An order without a buyer counts for nobody ───────────────────────────
# ── A tampered order count fails the parity check ────────────────────────
