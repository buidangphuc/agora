"""Runs INSIDE the featurestore job image (mounted at /work by ofb_flow).

Reads /work/plan.json and prints one JSON line on stdout: the rows of /data/order_facts.parquet for the
planned order ids. Read-only.
"""

from __future__ import annotations

import json
import os

import duckdb

PLAN = json.load(open("/work/plan.json"))  # noqa: SIM115


def orders() -> dict:
    path = "/data/order_facts.parquet"
    if not os.path.exists(path):
        return {"columns": [], "rows": []}
    rel = f"read_parquet('{path}')"
    cols = [c[0] for c in duckdb.execute(f"DESCRIBE SELECT * FROM {rel}").fetchall()]
    rows = []
    if "buyer_id" in cols:
        for oid in PLAN.get("order_ids", []):
            rows += [
                dict(
                    zip(
                        ("order_id", "listing_id", "buyer_id", "quantity", "status"), r, strict=True
                    )
                )
                for r in duckdb.execute(
                    f"SELECT order_id, listing_id, buyer_id, quantity, status FROM {rel} WHERE order_id = ?",
                    [oid],
                ).fetchall()
            ]
    return {"columns": cols, "rows": rows}


print(json.dumps(orders()))
