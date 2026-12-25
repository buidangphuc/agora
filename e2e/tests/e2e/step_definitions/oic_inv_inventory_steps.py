"""Steps for inventory/oic_inv_inventory_reservations.feature (port-order-inventory-correctness).

Black box through the gateway: seller listing, buyer checkout, stock via GetListing.
TTL scenarios sit out the effective sweep wait read from the
running containers (see tests/e2e/support/oic_inv_stack.py) and are tagged @destructive.
"""

from __future__ import annotations

import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.flows.oic_inv_flow import (
    checkout,
    create_listing,
    fill_cart,
    fixture,
    make_buyer,
    order_status,
    register,
    stock_of,
)
from tests.e2e.support import oic_inv_stack as stack
from tests.e2e.support.world import World


# ── Givens ───────────────────────────────────────────────────────────────
@given(parsers.parse("a seller with a listing whose stock is {stock:d}"))
def seller_with_listing(world: World, stock: int) -> None:
    seller = register(world, "seller")
    fixture(world).sellers.append(seller)
    create_listing(world, seller, stock)


@given("a buyer with a saved address")
def buyer_with_address(world: World) -> None:
    make_buyer(world)


@given("the reservation sweep wait fits the run")
def sweep_wait_fits(world: World) -> None:
    wait = stack.require_wait_within_budget()
    world.state.extra["oic_inv_wait_s"] = wait
    world.logger.info(f"reservation sweep wait: {wait:.0f}s")


# ── Whens ────────────────────────────────────────────────────────────────
@when(parsers.parse("the buyer checks out quantity {qty:d} of the listing through the gateway"))
def buyer_checks_out(world: World, qty: int) -> None:
    fx = fixture(world)
    fill_cart(world, fx.buyer, [(fx.listings[0], qty)])
    checkout(world, fx.buyer)


@when("more than the reservation TTL plus two sweep intervals of both services pass")
def wait_out_sweeps(world: World) -> None:
    wait = world.state.extra.get("oic_inv_wait_s") or stack.require_wait_within_budget()
    deadline = time.monotonic() + wait
    # Poll a cheap read instead of one long sleep so a dead stack surfaces early.
    fx = fixture(world)
    while time.monotonic() < deadline:
        stock_of(world, fx.listings[0])
        time.sleep(min(5.0, max(0.0, deadline - time.monotonic())))


# ── Thens ────────────────────────────────────────────────────────────────
@then(parsers.parse("the listing's stock read through the gateway is {expected:d}"))
def stock_is(world: World, expected: int) -> None:
    listing_id = fixture(world).listings[0]
    actual = stock_of(world, listing_id)
    assert actual == expected, f"listing {listing_id}: stock {actual}, expected {expected}"


@then("the buyer's order is still Pending")
def order_still_pending(world: World) -> None:
    fx = fixture(world)
    status = order_status(world, fx.buyer, fx.orders[0]["id"])
    assert status == "ORDER_STATUS_PENDING", f"order status {status}"
