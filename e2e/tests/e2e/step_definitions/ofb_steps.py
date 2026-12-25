"""Steps for featurestore/order_features.feature (area ofb).

Real stack: a buyer who agreed to personalisation views a listing and pays a two-line order through the
gateway; the order reaches `order_facts` via Kafka and is exported to `order_facts.parquet` on the
analytics volume (read through the job image). The job runs as the real image on the stack network and
writes Redis DB 3.

The order is shared with forecast/nightly_forecast.feature (see `_shared`). The first scenario that needs it
creates it and waits for the export (PARQUET_EXPORT_INTERVAL_SECONDS, 15 s in compose/standing.yaml). Override the wait
with OFB_EXPORT_WAIT_S.
"""

from __future__ import annotations

import json
import os
import time
import uuid
from dataclasses import dataclass, field
from pathlib import Path

import pytest
from pytest_bdd import then, when

from tests.e2e.flows import feature_views as fv
from tests.e2e.flows import fsm_job_flow as fsm
from tests.e2e.flows import ofb_flow as ofb
from tests.e2e.support import efe_support as e
from tests.e2e.support import oic_order_support as oic
from tests.e2e.support import tii_support as tii
from tests.e2e.support.oic_order_support import Actor, OicWorld, register

EXPORT_WAIT_S = float(os.getenv("OFB_EXPORT_WAIT_S", "390"))
POLL_S = 5.0
FEATURE = "paid_orders_30d"


@dataclass
class Shared:
    buyer: Actor
    order_id: str
    listings: list[str]
    exported: bool = False


_SHARED: Shared | None = None


def _view(w: OicWorld, buyer: Actor) -> None:
    body = tii.view(f"e2e-ofb-{uuid.uuid4().hex[:10]}", listingId=e.listing_id(w, "L1"))
    resp = tii.post_track([body], buyer.token, personalised=True)
    assert resp.status_code == 202, (resp.status_code, resp.text[:300])


def _pay(w: OicWorld, buyer: Actor, *listings: str) -> str:
    oic.post(w, buyer, oic.CART, "ClearCart", {})
    oic.ensure_address(w, buyer)
    for name in listings:
        oic.add_to_cart(w, buyer, name, 1)
    orders = oic.ok(oic.checkout(w, buyer, method=oic.ONLINE)).get("orders", [])
    assert len(orders) == 1, f"one seller, one checkout -> one order, got {orders}"
    order_id = orders[0]["id"]
    oic.pay_order(w, buyer, order_id)
    oic.wait_status(w, buyer, order_id, oic.PAID)
    return order_id


def _shared() -> Shared:
    """A new buyer who agreed to personalisation views a listing and pays one order of two listings of
    one seller, once per module."""
    global _SHARED
    if _SHARED is None:
        w = OicWorld()
        e.seller_with_listings(w, 2)
        buyer = register(w, "b1", "buyer")
        _view(w, buyer)
        order_id = _pay(w, buyer, "L1", "L2")
        _SHARED = Shared(buyer, order_id, [e.listing_id(w, "L1"), e.listing_id(w, "L2")])
    return _SHARED


def _wait_export(s: Shared) -> Shared:
    """Poll the analytics volume until the exports hold the order and the view."""
    if s.exported:
        return s
    deadline = time.monotonic() + EXPORT_WAIT_S
    orders: list[dict] = []
    probe: dict = {}
    while time.monotonic() < deadline:
        orders = ofb.inspect_orders([s.order_id])["rows"]
        probe = fsm.inspect("probe", users=[s.buyer.user_id], facts=[], listings=[])
        if len(orders) >= 2 and probe["users"].get(s.buyer.user_id):
            s.exported = True
            return s
        time.sleep(POLL_S)
    raise AssertionError(f"the export did not hold the batch in {EXPORT_WAIT_S}s: {orders} {probe}")


@dataclass
class Ctx:
    offline: Path
    data: dict = field(default_factory=dict)


@pytest.fixture
def ofbx():
    c = Ctx(offline=fsm.new_offline_dir())
    yield c
    fsm.drop_offline_dir(c.offline)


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


def _materialize(c: Ctx) -> None:
    r = ofb.run_job("materialize", c.offline)
    assert r.exit_code == 0, f"materialize exited {r.exit_code}:\n{r.output[-3000:]}"


# ── feature-materialization: A paid order becomes a user feature ─────────
@when(
    "a new buyer who agreed to personalisation views a listing and pays one order, the export cycle "
    "completes, and the materialisation job runs"
)
def ofb_paid_order_job(ofbx):
    ofbx.data["shared"] = _wait_export(_shared())
    _materialize(ofbx)


@then(f"the online paid_orders_30d of that buyer under {fv.label('user_activity')} is 1")
def ofb_online_paid_orders(ofbx):
    uid = ofbx.data["shared"].buyer.user_id
    f = _online_row("user_activity", uid)
    assert f is not None, f"no user_activity row of the buyer in Redis DB {ofb.REDIS_DB}"
    assert f[FEATURE] == 1, f
    assert f["views_7d"] == 1, f
