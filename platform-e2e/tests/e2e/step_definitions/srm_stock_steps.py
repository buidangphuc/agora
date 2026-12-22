"""Steps for search/search_stock_read_model.feature (change port-search-read-model-correctness)."""

from __future__ import annotations

from pytest_bdd import given, parsers, then, when

from tests.e2e.flows import listing_stock_support as lsl
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

MAIN = "main"


# ── givens ───────────────────────────────────────────────────────────────
@given(parsers.parse("a published listing with stock {stock:d} that appears in search"))
def listing_in_search(world: World, stock: int) -> None:
    s.create_listing(world, MAIN, stock=stock)
    s.wait_indexed(world, MAIN)


@given(
    parsers.parse(
        "a published listing with stock {stock:d} whose search stock is {shown:d} "
        "after a real checkout of quantity {qty:d}"
    )
)
def listing_after_checkout(world: World, stock: int, shown: int, qty: int) -> None:
    s.create_listing(world, MAIN, stock=stock)
    s.wait_indexed(world, MAIN)
    order = s.checkout(world, s.buyer_of(world), MAIN, qty)
    s.ctx(world).extra["order_id"] = order["id"]
    s.wait_stock(world, MAIN, shown)


# ── whens ────────────────────────────────────────────────────────────────
@when(parsers.parse("a buyer checks out quantity {qty:d} of it through the gateway"))
def buyer_checks_out(world: World, qty: int) -> None:
    order = s.checkout(world, s.buyer_of(world), MAIN, qty)
    s.ctx(world).extra["order_id"] = order["id"]


@when("the buyer cancels the order through the gateway")
def buyer_cancels(world: World) -> None:
    s.cancel_order(s.buyer_of(world), s.ctx(world).extra["order_id"])


@when(parsers.parse("the seller updates the listing's stock to {stock:d} through the gateway"))
def seller_edits_stock(world: World, stock: int) -> None:
    lid = s.listing(world, MAIN).id
    seller = s.seller_of(world)
    current = s.ok_json(s.post(s.LISTING + "GetListing", {"id": lid}))["listing"]
    delta = stock - int(current.get("stock", 0))
    s.ok_json(
        s.post(s.LISTING + "UpdateListing", {"listing": current, "stockDelta": delta}, seller.token)
    )


# ── thens ────────────────────────────────────────────────────────────────
@then(parsers.parse("within 30 seconds search returns that listing with stock {stock:d}"))
def search_shows_stock(world: World, stock: int) -> None:
    s.wait_stock(world, MAIN, stock)


@then(
    parsers.parse(
        "within 30 seconds GetListingStock for the searched listing returns stock {stock:d}"
    )
)
def lookup_shows_stock(world: World, stock: int) -> None:
    lid = s.listing(world, MAIN).id

    def _seen() -> bool:
        code, body = lsl.call([lid])
        assert code == "ok", f"GetListingStock: {code} {body}"
        return lsl.stock_by_entry(body) == [(lid, stock)]

    s.eventually(_seen, f"GetListingStock stock to be {stock}")


@then(
    "within 30 seconds an in-stock search for that query no longer returns or counts it while "
    "the same search without the filter returns it with stock 0"
)
def sold_out_hidden(world: World) -> None:
    c = s.ctx(world)
    lid = s.listing(world, MAIN).id
    # positive control first: the unfiltered read shows the sold-out listing with stock 0
    s.wait_stock(world, MAIN, 0)
    filtered = s.search(c.keyword, filters={"in_stock": "true"})
    assert lid not in s.hit_ids(filtered), f"sold-out listing returned: {filtered.text}"
    assert s.total_of(filtered) == 0, f"total still counts it: {filtered.text}"
