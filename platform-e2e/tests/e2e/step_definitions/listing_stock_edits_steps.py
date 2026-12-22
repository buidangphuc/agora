"""Steps for listing/listing_stock_edits.feature (change listing-stock-and-tracking-integrity)."""

from __future__ import annotations

import json
import os
import time
import uuid
from pathlib import Path

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import oic_order_support as s
from tests.e2e.support import plp_stack as stack

DRAFT = "LISTING_STATUS_DRAFT"
RETRY_S = 30.0
PROTO_DIR = Path(__file__).resolve().parents[4] / "team-domain" / "proto"
LISTING_PROTO = "platform/listing/v1/listing.proto"
DOMAIN_ADDR = os.getenv("STOCK_DOMAIN_ADDR", "team-domain-svc:50051")
GRPCURL_IMAGE = os.getenv("FLASH_HOLD_GRPCURL_IMAGE", "fullstorydev/grpcurl:latest")


def _actor(w: s.OicWorld, name: str) -> s.Actor:
    return w.actors[name]


def _listing_id(w: s.OicWorld, listing: str) -> str:
    return w.listings[listing]["id"]


def _read(w: s.OicWorld, listing: str, actor: s.Actor | None = None) -> dict:
    resp = s.post(w, actor, s.LISTING, "GetListing", {"id": _listing_id(w, listing)})
    return s.ok(resp)["listing"]


def _update(w: s.OicWorld, seller: str, body: dict) -> None:
    w.responses["last"] = s.post(w, _actor(w, seller), s.LISTING, "UpdateListing", body)


def _order_service_call(method: str, body: dict) -> None:
    proc = stack.docker(
        "run", "--rm", "--network", stack.stack_network(), "-v", f"{PROTO_DIR}:/proto:ro",
        GRPCURL_IMAGE, "-plaintext", "-import-path", "/proto", "-proto", LISTING_PROTO,
        "-H", "x-principal-id: service-team-order", "-H", "x-principal-type: service",
        "-H", "x-principal-scopes: listing.write", "-d", json.dumps(body), DOMAIN_ADDR,
        f"{s.LISTING.lstrip('/')}/{method}",
        check=False, timeout=120,
    )  # fmt: skip
    assert proc.returncode == 0, f"{method}: {proc.stderr or proc.stdout}"


def _without_variant(w: s.OicWorld, listing: str, variant: str) -> dict:
    cur = _read(w, listing)
    gone = w.data["variants"][variant]
    cur["variants"] = [v for v in cur.get("variants", []) if v.get("id") != gone]
    return {"listing": cur}


@given(
    parsers.parse(
        'a seller "{name}" who owns a listing "{listing}" with the variants "{a}" and "{b}" '
        "of stock {stock:d} each"
    )
)
def given_listing_with_variants(oic, name, listing, a, b, stock):
    seller = oic.actors.get(name) or s.register(oic, name, "seller")
    variants = [
        {"name": label, "sku": f"{label}-{uuid.uuid4().hex[:6]}", "price": 100_000, "stock": stock}
        for label in (a, b)
    ]
    resp = s.post(
        oic,
        seller,
        s.LISTING,
        "CreateListing",
        {
            "listing": {
                "title": f"[LSE] {listing} {uuid.uuid4().hex[:6]}",
                "categoryId": "cat-electronics",
                "price": 100_000,
                "stock": stock,
                "status": "LISTING_STATUS_PUBLISHED",
                "currency": "VND",
                "description": "listing stock edits e2e",
                "variants": variants,
            }
        },
    )
    created = s.ok(resp).get("listing") or {}
    assert created.get("id"), resp.text
    oic.listings[listing] = {"id": created["id"], "seller": seller, "initial": stock}
    stored = _read(oic, listing)
    oic.data["variants"] = {v["name"]: v["id"] for v in stored.get("variants", [])}
    assert set(oic.data["variants"]) == {a, b}, stored


@when(
    parsers.parse(
        '"{seller}" edits the title of "{listing}" while sending the stale stock {stock:d}'
    )
)
def when_stale_edit(oic, seller, listing, stock):
    cur = _read(oic, listing)
    cur["title"] = f"renamed {uuid.uuid4().hex[:8]}"
    cur["stock"] = stock
    oic.data["new_title"] = cur["title"]
    _update(oic, seller, {"listing": cur})


@when(parsers.parse('"{seller}" sends a new title and a stock delta of {delta:d} for "{listing}"'))
def when_delta_with_title(oic, seller, delta, listing):
    cur = _read(oic, listing)
    oic.data[f"title:{listing}"] = cur["title"]
    cur["title"] = f"renamed {uuid.uuid4().hex[:8]}"
    _update(oic, seller, {"listing": cur, "stockDelta": delta})


@when(parsers.parse('"{seller}" updates "{listing}" without the variant "{variant}"'))
def when_remove_variant(oic, seller, listing, variant):
    _update(oic, seller, _without_variant(oic, listing, variant))


@when(
    parsers.parse(
        'the order service reserves {qty:d} of the variant "{variant}" of "{listing}" '
        "without committing"
    )
)
def when_reserve_uncommitted(oic, qty, variant, listing):
    body = {
        "listingId": _listing_id(oic, listing),
        "variantId": oic.data["variants"][variant],
        "quantity": qty,
        "reservationId": str(uuid.uuid4()),
    }
    _order_service_call("ReserveStock", body)
    oic.data["hold"] = body


@when("the order service releases that reservation")
def when_release_reservation(oic):
    _order_service_call("ReleaseStock", oic.data["hold"])


@when(
    parsers.parse(
        '"{seller}" repeats removing the variant "{variant}" from "{listing}" until it succeeds'
    )
)
def when_remove_variant_until_ok(oic, seller, variant, listing):
    deadline = time.monotonic() + RETRY_S
    while True:
        _update(oic, seller, _without_variant(oic, listing, variant))
        if oic.responses["last"].status_code == 200 or time.monotonic() >= deadline:
            return
        time.sleep(1)


@when(parsers.parse('"{seller}" moves "{listing}" to draft'))
def when_move_to_draft(oic, seller, listing):
    cur = _read(oic, listing, _actor(oic, seller))
    cur["status"] = DRAFT
    _update(oic, seller, {"listing": cur})
    s.ok(oic.responses["last"])


@then(parsers.parse('the title of "{listing}" is the new title'))
def then_title_new(oic, listing):
    assert _read(oic, listing)["title"] == oic.data["new_title"]


@then(parsers.parse('the title of "{listing}" is unchanged'))
def then_title_unchanged(oic, listing):
    assert _read(oic, listing)["title"] == oic.data[f"title:{listing}"]


@then(parsers.parse('the variant "{variant}" of "{listing}" still exists'))
def then_variant_exists(oic, variant, listing):
    ids = {v.get("id") for v in _read(oic, listing).get("variants", [])}
    assert oic.data["variants"][variant] in ids, ids


@then(parsers.parse('the variant "{variant}" of "{listing}" is gone'))
def then_variant_gone(oic, variant, listing):
    ids = {v.get("id") for v in _read(oic, listing).get("variants", [])}
    assert oic.data["variants"][variant] not in ids, ids


@then(parsers.parse('the owner "{seller}" reads the stock of "{listing}" as {stock:d}'))
def then_stock_read_by_owner(oic, listing, seller, stock):
    got = int(_read(oic, listing, _actor(oic, seller)).get("stock", 0))
    assert got == stock, f"stock of {listing} is {got}, expected {stock}"
