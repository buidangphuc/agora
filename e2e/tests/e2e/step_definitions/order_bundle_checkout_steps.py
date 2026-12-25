"""Steps of order/bundle_checkout.feature (change order-bundle-checkout).

Black box through the gateway: sellers, listings and bundles are seeded with the real API,
buyers add bundles and check out, the seller changes a listing (unpublish, price) through
UpdateListing. Bundles stored before the CreateBundle rules (foreign owner, variant listing,
price at or above the sum) are inserted into listing's `bundles` table, as the
bundle-integrity feature does, because the API refuses them now.
"""

from __future__ import annotations

import os
import subprocess
import uuid
from typing import Any

import httpx
import pytest
from pytest_bdd import given, parsers, then, when

from src.api.services import variant_options
from tests.e2e.support.oic_order_support import (
    CART,
    LISTING,
    ORDER,
    Actor,
    OicWorld,
    ensure_address,
    get_order,
    ok,
    post,
    register,
)

PAID = "ORDER_STATUS_PAID"
DEFAULT = "buyer"


def _psql(sql: str) -> str:
    out = subprocess.run(
        [
            "docker", "exec", os.getenv("BCO_POSTGRES_CONTAINER") or os.getenv("POSTGRES_CONTAINER", "agora-postgres-1"),
            "psql", "-U", "postgres", "-d", "listing_db", "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
        ],
        capture_output=True, text=True, timeout=60, check=True,
    )  # fmt: skip
    return out.stdout


@pytest.fixture
def bco():
    w = OicWorld()
    w.data.update(bundles={}, stored_ids=[], main=None)
    yield w
    for bundle_id in w.data["stored_ids"]:
        _psql(f"DELETE FROM bundles WHERE id = '{bundle_id}'")


# ── seeding helpers ──────────────────────────────────────────────────────
def _new_listing(
    w: OicWorld, owner: Actor, price: int, stock: int = 50, variants: bool = False
) -> str:
    listing: dict[str, Any] = {
        "title": f"[BCO] {uuid.uuid4().hex[:8]}",
        "categoryId": "cat-electronics",
        "price": price,
        "stock": stock,
        "status": "LISTING_STATUS_PUBLISHED",
        "currency": "VND",
        "description": "bundle checkout e2e",
    }
    if variants:
        listing["variants"] = [
            {
                "options": variant_options(color=color),
                "sku": f"{color}-{uuid.uuid4().hex[:6]}",
                "price": price,
                "stock": 5,
            }
            for color in ("do", "xanh-duong")
        ]
    resp = post(w, owner, LISTING, "CreateListing", {"listing": listing})
    listing_id = (ok(resp).get("listing") or {}).get("id", "")
    assert listing_id, resp.text
    return listing_id


def _seller(w: OicWorld) -> Actor:
    if "seller" not in w.actors:
        register(w, "seller", "seller")
    return w.actors["seller"]


def _register_bundle(w: OicWorld, label: str, ids: list[str], price: int, bundle_id: str) -> None:
    w.data["bundles"][label] = {"id": bundle_id, "listings": ids, "price": price}
    if w.data["main"] is None:
        w.data["main"] = label


def _create_bundle(w: OicWorld, label: str, ids: list[str], price: int) -> None:
    resp = post(
        w, _seller(w), LISTING, "CreateBundle",
        {"title": f"bundle {uuid.uuid4().hex[:6]}", "listingIds": ids, "bundlePrice": price},
    )  # fmt: skip
    bundle_id = (ok(resp).get("bundle") or {}).get("id", "")
    assert bundle_id, resp.text
    _register_bundle(w, label, ids, price, bundle_id)


def _bundle(w: OicWorld, label: str | None = None) -> dict[str, Any]:
    return w.data["bundles"][label or w.data["main"]]


def _buyer(w: OicWorld, label: str = DEFAULT) -> Actor:
    return w.actors[f"buyer:{label}"]


def _make_buyer(w: OicWorld, label: str) -> Actor:
    actor = register(w, f"buyer:{label}", "buyer")
    ensure_address(w, actor)
    return actor


def _add_bundle(
    w: OicWorld, actor: Actor | None, label: str | None, quantity: int
) -> httpx.Response:
    bundle_id = _bundle(w, label)["id"] if label != "unknown" else f"missing-{uuid.uuid4().hex}"
    resp = post(w, actor, CART, "AddBundleToCart", {"bundleId": bundle_id, "quantity": quantity})
    w.responses["bundle"] = resp
    return resp


# ── Given ────────────────────────────────────────────────────────────────
@given(
    parsers.parse(
        "a seller with a published bundle of listings priced {a:d} and {b:d} at bundle price {p:d}"
    )
)
def seller_bundle(bco: OicWorld, a: int, b: int, p: int) -> None:
    seller = _seller(bco)
    bco.data["priced"] = [a, b]
    _create_bundle(bco, "main", [_new_listing(bco, seller, a), _new_listing(bco, seller, b)], p)


@given("a buyer with a saved address")
def buyer_with_address(bco: OicWorld) -> None:
    _make_buyer(bco, DEFAULT)


@given(parsers.parse("the buyer has the bundle in the cart with quantity {qty:d}"))
def buyer_has_bundle(bco: OicWorld, qty: int) -> None:
    ok(_add_bundle(bco, _buyer(bco), None, qty))


# ── When ─────────────────────────────────────────────────────────────────


@when("the buyer previews the checkout")
def buyer_previews(bco: OicWorld) -> None:
    bco.responses["preview"] = post(bco, _buyer(bco), ORDER, "PreviewCheckout", {})
    bco.responses["checkout"] = bco.responses["preview"]


@when("the buyer places the order")
def buyer_places(bco: OicWorld) -> None:
    resp = post(bco, _buyer(bco), ORDER, "CreateOrder", {"paymentMethod": "PAYMENT_METHOD_COD"})
    bco.responses["order"] = resp
    bco.responses["checkout"] = resp


@when("the seller reads the order")
def seller_reads(bco: OicWorld) -> None:
    order_id = ok(bco.responses["order"])["orders"][0]["id"]
    bco.data["seller_order"] = get_order(bco, _seller(bco), order_id)


# ── Then ─────────────────────────────────────────────────────────────────


@then(parsers.parse("the preview items subtotal is {amount:d}"))
def preview_subtotal(bco: OicWorld, amount: int) -> None:
    preview = ok(bco.responses["preview"])
    assert int(preview.get("itemsSubtotal", 0)) == amount, preview


@then(parsers.parse("the order total is the bundle price {price:d} plus its shipping fee"))
def order_total(bco: OicWorld, price: int) -> None:
    orders = ok(bco.responses["order"]).get("orders", [])
    assert len(orders) == 1, orders
    order = get_order(bco, _buyer(bco), orders[0]["id"])
    assert int(order["totalAmount"]) == price + int(order.get("shippingFee", 0)), order


@then(
    parsers.parse(
        "every item of the order carries the bundle id and the discounts sum to {total:d}"
    )
)
def order_items_tagged(bco: OicWorld, total: int) -> None:
    items = bco.data["seller_order"].get("items", [])
    assert len(items) == 2, items
    assert all(i.get("bundleId") == _bundle(bco)["id"] for i in items), items
    assert sum(int(i.get("bundleDiscount", 0)) for i in items) == total, items
