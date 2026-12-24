"""Bundle integrity (domain-bundle-integrity): CreateBundle / GetBundle / ListBundlesBySeller
through the gateway. Listings are seeded through the real API; the legacy bundle (B12) is
inserted straight into listing's `bundles` table because the API now refuses it."""

from __future__ import annotations

import os
import subprocess
import uuid


from tests.e2e.support.oic_order_support import (
    LISTING,
    Actor,
    OicWorld,
    ok,
    post,
)


def _psql(sql: str) -> str:
    out = subprocess.run(
        [
            "docker", "exec", os.getenv("BDL_POSTGRES_CONTAINER") or os.getenv("POSTGRES_CONTAINER", "agora-postgres-1"),
            "psql", "-U", "postgres", "-d", "listing_db", "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
        ],
        capture_output=True, text=True, timeout=60, check=True,
    )  # fmt: skip
    return out.stdout


def _new_listing(w: OicWorld, owner: Actor, price: int, variants: bool = False) -> str:
    listing = {
        "title": f"[BDL] {uuid.uuid4().hex[:8]}",
        "categoryId": "cat-electronics",
        "price": price,
        "stock": 50,
        "status": "LISTING_STATUS_PUBLISHED",
        "currency": "VND",
        "description": "bundle integrity e2e",
    }
    if variants:
        listing["variants"] = [
            {"name": "Red", "sku": f"R-{uuid.uuid4().hex[:6]}", "price": price, "stock": 5},
            {"name": "Blue", "sku": f"B-{uuid.uuid4().hex[:6]}", "price": price, "stock": 5},
        ]
    resp = post(w, owner, LISTING, "CreateListing", {"listing": listing})
    listing_id = (ok(resp).get("listing") or {}).get("id", "")
    assert listing_id, resp.text
    return listing_id


def _seller(w: OicWorld) -> Actor:
    return w.actors["seller"]


def _create(w: OicWorld, actor: Actor, ids: list[str], price: int) -> None:
    resp = post(
        w, actor, LISTING, "CreateBundle",
        {"title": f"bundle {uuid.uuid4().hex[:6]}", "listingIds": ids, "bundlePrice": price},
    )  # fmt: skip
    w.responses["bundle"] = resp
    w.data["calls"].append(resp)
