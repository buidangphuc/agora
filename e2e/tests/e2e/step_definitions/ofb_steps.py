"""Steps for order-facts-buyer (area ofb).

Real stack: a buyer pays a two-line order through the gateway; the order reaches `order_facts` via
Kafka and is exported to `order_facts.parquet` on the analytics volume (read through the job image).
The job runs as the real image on the stack network and writes Redis DB 3. The window, count and
missing-buyer scenarios feed that same image synthetic order lines (ofb_flow.make_inputs).

One paid order is shared by the two real-stack scenarios (see `_shared`); the first scenario that
needs it creates it and waits for the export (PARQUET_EXPORT_INTERVAL_SECONDS, 300 s locally).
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
    rows: list[dict] = field(default_factory=list)
    exported: bool = False


_SHARED: Shared | None = None


def _shared() -> Shared:
    """A new buyer pays one order of two listings (one seller), once per module.

    A visitor's view comes first: the job refuses a run in which no listing has any activity.
    """
    global _SHARED
    if _SHARED is None:
        w = OicWorld()
        e.seller_with_listings(w, 2)
        view = tii.view(f"e2e-ofb-{uuid.uuid4().hex[:10]}", listingId=e.listing_id(w, "L1"))
        resp = tii.post_track([view])
        assert resp.status_code == 202, (resp.status_code, resp.text[:300])
        buyer = register(w, "b1", "buyer")
        oic.post(w, buyer, oic.CART, "ClearCart", {})
        oic.ensure_address(w, buyer)
        oic.add_to_cart(w, buyer, "L1", 1)
        oic.add_to_cart(w, buyer, "L2", 1)
        orders = oic.ok(oic.checkout(w, buyer)).get("orders", [])
        assert len(orders) == 1, f"one seller, one checkout -> one order, got {orders}"
        order_id = orders[0]["id"]
        oic.pay_order(w, buyer, order_id)
        oic.wait_status(w, buyer, order_id, oic.PAID)
        _SHARED = Shared(buyer, order_id, [e.listing_id(w, "L1"), e.listing_id(w, "L2")])
    return _SHARED


def _wait_export(s: Shared) -> Shared:
    """Poll the analytics volume until order_facts.parquet holds both lines of the order."""
    if s.exported:
        return s
    deadline = time.monotonic() + EXPORT_WAIT_S
    last: dict = {}
    while time.monotonic() < deadline:
        last = ofb.inspect_orders([s.order_id])
        if len(last["rows"]) >= 2:
            s.rows, s.exported = last["rows"], True
            return s
        time.sleep(POLL_S)
    raise AssertionError(
        f"order_facts.parquet did not hold order {s.order_id} in {EXPORT_WAIT_S}s: {last}"
    )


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


def _online_features(user: str) -> dict | None:
    key = f"fs:user_activity:v2:{user}"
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
@when("a new buyer pays one order, the export cycle completes, and the materialisation job runs")
def ofb_paid_order_job(ofbx):
    ofbx.data["shared"] = _wait_export(_shared())
    ofbx.as_of = ""
    _materialize(ofbx, synthetic=False)


@then(
    "the online paid_orders_30d of that buyer under user_activity@v2 is 1, and that buyer has a row "
    "although they posted no tracking event"
)
def ofb_online_paid_orders(ofbx):
    uid = ofbx.data["shared"].buyer.user_id
    f = _online_features(uid)
    assert f is not None, f"fs:user_activity:v2:{uid} is not in Redis DB {ofb.REDIS_DB}"
    assert f[FEATURE] == 1, f
    assert f["views_7d"] == 0, f"the buyer posted no tracking event but has views: {f}"


# ── Only orders in the 30 days before AS_OF count ────────────────────────
# ── An order without a buyer counts for nobody ───────────────────────────
# ── A tampered order count fails the parity check ────────────────────────
