"""Bundle integrity (domain-bundle-integrity): CreateBundle / GetBundle / ListBundlesBySeller
through the gateway. Listings are seeded through the real API; the legacy bundle (B12) is
inserted straight into team-domain's `bundles` table because the API now refuses it."""

from __future__ import annotations

import os
import subprocess
import uuid

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support.oic_order_support import (
    LISTING,
    Actor,
    OicWorld,
    code_of,
    ok,
    post,
    register,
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


@pytest.fixture
def bdl():
    w = OicWorld()
    w.data.update(own=[], calls=[], legacy_ids=[])
    yield w
    for bundle_id in w.data["legacy_ids"]:
        _psql(f"DELETE FROM bundles WHERE id = '{bundle_id}'")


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


def _bundles_of_seller(w: OicWorld) -> list[dict]:
    seller = _seller(w)
    resp = post(w, seller, LISTING, "ListBundlesBySeller", {"sellerId": seller.user_id})
    return ok(resp).get("bundles") or []


@given(parsers.parse("a seller owns published listings priced {a:d} and {b:d}"))
def seller_two_listings(bdl: OicWorld, a: int, b: int) -> None:
    seller = register(bdl, "seller", "seller")
    bdl.data["own"] = [_new_listing(bdl, seller, a), _new_listing(bdl, seller, b)]


@given(parsers.parse("another seller owns a published listing priced {price:d}"))
def other_seller_listing(bdl: OicWorld, price: int) -> None:
    other = register(bdl, "other", "seller")
    bdl.data["foreign"] = _new_listing(bdl, other, price)


def _resolve(w: OicWorld, ref: str) -> str:
    ref = ref.strip()
    if ref == "unknown":
        return f"missing-{uuid.uuid4().hex}"
    if ref in ("foreign", "variant"):
        return w.data[ref]
    assert ref.startswith("own"), ref
    return w.data["own"][int(ref[3:]) - 1]


def _create(w: OicWorld, actor: Actor, ids: list[str], price: int) -> None:
    resp = post(
        w, actor, LISTING, "CreateBundle",
        {"title": f"bundle {uuid.uuid4().hex[:6]}", "listingIds": ids, "bundlePrice": price},
    )  # fmt: skip
    w.responses["bundle"] = resp
    w.data["calls"].append(resp)


@when(parsers.parse('the seller creates a bundle of "{refs}" priced {price:d}'))
def seller_creates_refs(bdl: OicWorld, refs: str, price: int) -> None:
    ids = [_resolve(bdl, r) for r in refs.split(",")]
    bdl.data["requested_ids"] = ids
    _create(bdl, _seller(bdl), ids, price)


@then("the bundle call succeeds")
def call_succeeds(bdl: OicWorld) -> None:
    resp = bdl.responses["bundle"]
    assert resp.status_code == 200, f"HTTP {resp.status_code}: {resp.text[:400]}"
    bdl.data["bundle"] = resp.json().get("bundle") or {}
    assert bdl.data["bundle"].get("id"), resp.text


@then(parsers.parse("the bundle call fails with {code}"))
def call_fails(bdl: OicWorld, code: str) -> None:
    resp = bdl.responses["bundle"]
    assert resp.status_code != 200, f"expected {code}, call succeeded: {resp.text[:300]}"
    assert code_of(resp).upper() == code, f"expected {code}, got {code_of(resp)}: {resp.text[:300]}"


@then(parsers.parse('the bundle belongs to the seller and lists "{refs}" in that order'))
def bundle_owner_and_order(bdl: OicWorld, refs: str) -> None:
    bundle = bdl.data["bundle"]
    assert bundle.get("sellerId") == _seller(bdl).user_id, bundle
    assert bundle.get("listingIds") == [_resolve(bdl, r) for r in refs.split(",")], bundle


@then("GetBundle returns the created bundle")
def get_bundle_returns_created(bdl: OicWorld) -> None:
    created = bdl.data["bundle"]
    resp = post(bdl, _seller(bdl), LISTING, "GetBundle", {"id": created["id"]})
    got = ok(resp).get("bundle") or {}
    assert got.get("id") == created["id"], got
    assert got.get("listingIds") == created.get("listingIds"), got
    assert int(got.get("bundlePrice", 0)) == int(created.get("bundlePrice", 0)), got


@then("the seller has no stored bundle")
def seller_has_none(bdl: OicWorld) -> None:
    bundles = _bundles_of_seller(bdl)
    assert not bundles, f"a bundle was stored: {bundles}"
