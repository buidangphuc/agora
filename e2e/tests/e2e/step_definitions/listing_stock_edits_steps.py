"""Steps for listing/listing_stock_edits.feature (change listing-stock-and-tracking-integrity)."""

from __future__ import annotations

import uuid

from pytest_bdd import parsers, then, when

from tests.e2e.support import oic_order_support as s

DRAFT = "LISTING_STATUS_DRAFT"


def _actor(w: s.OicWorld, name: str) -> s.Actor:
    return w.actors[name]


def _listing_id(w: s.OicWorld, listing: str) -> str:
    return w.listings[listing]["id"]


def _read(w: s.OicWorld, listing: str, actor: s.Actor | None = None) -> dict:
    resp = s.post(w, actor, s.LISTING, "GetListing", {"id": _listing_id(w, listing)})
    return s.ok(resp)["listing"]


def _update(w: s.OicWorld, seller: str, body: dict) -> None:
    w.responses["last"] = s.post(w, _actor(w, seller), s.LISTING, "UpdateListing", body)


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


@when(parsers.parse('"{seller}" moves "{listing}" to draft'))
def when_move_to_draft(oic, seller, listing):
    cur = _read(oic, listing, _actor(oic, seller))
    cur["status"] = DRAFT
    _update(oic, seller, {"listing": cur})
    s.ok(oic.responses["last"])


@then(parsers.parse('the title of "{listing}" is the new title'))
def then_title_new(oic, listing):
    assert _read(oic, listing)["title"] == oic.data["new_title"]


@then(parsers.parse('the owner "{seller}" reads the stock of "{listing}" as {stock:d}'))
def then_stock_read_by_owner(oic, listing, seller, stock):
    got = int(_read(oic, listing, _actor(oic, seller)).get("stock", 0))
    assert got == stock, f"stock of {listing} is {got}, expected {stock}"
