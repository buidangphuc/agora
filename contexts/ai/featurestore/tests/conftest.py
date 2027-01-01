"""Fixture Parquet inputs written with pyarrow, in the warehouse schemas (analytics warehouse.go)."""

from __future__ import annotations

import json
import shutil
from datetime import datetime, timedelta
from pathlib import Path

import fakeredis
import pyarrow as pa
import pyarrow.parquet as pq
import pytest

from featurestore.settings import Settings

AS_OF = datetime(2026, 10, 9, 12, 0, 0)
ROOT = Path(__file__).resolve().parent.parent

EVENTS = pa.schema(
    [
        ("event_id", pa.string()),
        ("event_type", pa.string()),
        ("listing_id", pa.string()),
        ("occurred_at", pa.timestamp("us")),
        ("ingested_at", pa.timestamp("us")),
        ("principal_type", pa.string()),
        ("user_key", pa.string()),
        ("position", pa.int32()),
        ("impression_id", pa.string()),
        ("consent_personalization", pa.bool_()),
        ("consent_version", pa.int32()),
    ]
)
CONSENT_COLUMNS = ["consent_personalization", "consent_version"]
GRANTED = (True, 1)
DENIED = (False, 1)
FACTS = pa.schema(
    [
        ("event_id", pa.string()),
        ("fact", pa.string()),
        ("user_id", pa.string()),
        ("listing_id", pa.string()),
        ("seller_id", pa.string()),
        ("rating", pa.int32()),
        ("occurred_at", pa.timestamp("us")),
        ("ingested_at", pa.timestamp("us")),
    ]
)
ORDERS = pa.schema(
    [
        ("event_id", pa.string()),
        ("order_id", pa.string()),
        ("listing_id", pa.string()),
        ("variant_id", pa.string()),
        ("seller_id", pa.string()),
        ("quantity", pa.int32()),
        ("unit_price", pa.int64()),
        ("currency", pa.string()),
        ("occurred_at", pa.timestamp("us")),
        ("status", pa.string()),
        ("buyer_id", pa.string()),
        ("ordered_at", pa.timestamp("us")),
    ]
)
LISTINGS = pa.schema(
    [
        ("listing_id", pa.string()),
        ("seller_id", pa.string()),
        ("updated_at", pa.timestamp("us")),
        ("category_id", pa.string()),
        ("price", pa.int64()),
    ]
)


def write_listings(d: Path, listings, drop=()):
    """listing_sellers.parquet in the warehouse schema; `drop` removes columns (an older exporter)."""
    rows = [
        {
            "listing_id": x["id"],
            "seller_id": x.get("seller", "s1"),
            "updated_at": x["at"],
            "category_id": x.get("category"),
            "price": x.get("price"),
        }
        for x in listings
    ]
    schema = LISTINGS
    if any("status" in x for x in listings):
        for row, x in zip(rows, listings, strict=True):
            row["status"] = x.get("status")
        schema = LISTINGS.append(pa.field("status", pa.string()))
    table = pa.Table.from_pylist(rows, schema=schema)
    for col in drop:
        table = table.drop_columns([col])
    pq.write_table(table, d / "listing_sellers.parquet")


def write_inputs(d: Path, events=(), facts=(), orders=(), listings=None):
    """An event dict may carry "consent" (personalization, version), granted by default.

    A fact dict may carry "review_id"; the column is written only when some fact has the key
    (so an old export without it stays reproducible)."""
    ev = [
        {
            "event_id": e["id"],
            "event_type": e["type"],
            "listing_id": e.get("listing"),
            "occurred_at": e["at"],
            "ingested_at": e.get("ing", e["at"]),
            "principal_type": e.get("ptype", "USER"),
            "user_key": e["user"],
            "position": e.get("position"),
            "impression_id": e.get("impression"),
            "consent_personalization": e.get("consent", GRANTED)[0],
            "consent_version": e.get("consent", GRANTED)[1],
        }
        for e in events
    ]
    fa = [
        {
            "event_id": f["id"],
            "fact": f["fact"],
            "user_id": f["user"],
            "listing_id": f.get("listing"),
            "seller_id": f.get("seller"),
            "rating": f.get("rating"),
            "occurred_at": f["at"],
            "ingested_at": f.get("ing", f["at"]),
        }
        for f in facts
    ]
    oa = [
        {
            "event_id": o["id"],
            "order_id": o.get("order", o["id"]),
            "listing_id": o["listing"],
            "variant_id": "",
            "seller_id": "s",
            "quantity": 1,
            "unit_price": 1,
            "currency": "VND",
            "occurred_at": o["at"],
            "status": o.get("status", "PAID"),
            "buyer_id": o.get("buyer"),
            "ordered_at": o.get("ordered_at"),
        }
        for o in orders
    ]
    fact_schema = FACTS
    if any("review_id" in f for f in facts):
        for row, f in zip(fa, facts, strict=True):
            row["review_id"] = f.get("review_id")
        fact_schema = FACTS.append(pa.field("review_id", pa.string()))
    pq.write_table(pa.Table.from_pylist(ev, schema=EVENTS), d / "tracking_events_resolved.parquet")
    pq.write_table(pa.Table.from_pylist(fa, schema=fact_schema), d / "engagement_facts.parquet")
    pq.write_table(pa.Table.from_pylist(oa, schema=ORDERS), d / "order_facts.parquet")
    if listings is not None:
        write_listings(d, listings)


def h(hours_before):
    return AS_OF - timedelta(hours=hours_before)


def d(days_before, extra_hours=0):
    return AS_OF - timedelta(days=days_before, hours=extra_hours)


@pytest.fixture
def dirs(tmp_path):
    (tmp_path / "in").mkdir()
    (tmp_path / "out").mkdir()
    return tmp_path / "in", tmp_path / "out"


@pytest.fixture
def redis():
    return fakeredis.FakeRedis(decode_responses=True)


@pytest.fixture
def env(dirs):
    i, o = dirs
    return {
        "FEATURESTORE_INPUT_DIR": str(i),
        "FEATURESTORE_OFFLINE_DIR": str(o),
        "FEATURESTORE_REDIS_URL": "redis://unused",
        "AS_OF": AS_OF.strftime("%Y-%m-%dT%H:%M:%SZ"),
    }


@pytest.fixture
def settings(env):
    return Settings.from_env(env)


@pytest.fixture
def registry_copy(tmp_path):
    dst = tmp_path / "registry"
    shutil.copytree(ROOT / "registry", dst)
    return dst


def manifest_of(out: Path, stamp: str) -> dict:
    return json.loads((out / "runs" / stamp / "manifest.json").read_text())
